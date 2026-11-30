package services

import (
	"fmt"
	"time"

	"project/internal/database"
	"project/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func CheckInAppointment(db *gorm.DB, org models.Organization, apptID uint, actorUserID uint) (*models.QueueEntry, error) {
	var entry models.QueueEntry

	err := database.WithTenantTx(db, org.ID, func(tx *gorm.DB) error {
		var appt models.Appointment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("Branch").Preload("Patient").Preload("Doctor").
			Where("id = ? AND organization_id = ?", apptID, org.ID).
			First(&appt).Error; err != nil {
			return fmt.Errorf("appointment not found")
		}

		if appt.Status != models.ApptConfirmed {
			return fmt.Errorf("only confirmed appointments can be checked in (current: %s)", appt.Status)
		}

		// Lock the doctor row to serialize concurrent check-ins and token generation
		var doc models.OrgDoctor
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND organization_id = ?", appt.DoctorID, org.ID).
			First(&doc).Error; err != nil {
			return fmt.Errorf("doctor not found")
		}

		tz := appt.Branch.Timezone
		if tz == "" {
			tz = org.Timezone
		}
		loc := loadLocation(tz)
		queueDate := time.Now().In(loc).Format("2006-01-02")

		// Serialize token generation per doctor+branch+date
		var maxToken int
		tx.Model(&models.QueueEntry{}).
			Where("organization_id = ? AND branch_id = ? AND doctor_id = ? AND queue_date = ?",
				org.ID, appt.BranchID, appt.DoctorID, queueDate).
			Select("COALESCE(MAX(token_number), 0)").
			Scan(&maxToken)

		var activeCount int64
		tx.Model(&models.QueueEntry{}).
			Where("organization_id = ? AND branch_id = ? AND doctor_id = ? AND queue_date = ? AND status IN ?",
				org.ID, appt.BranchID, appt.DoctorID, queueDate,
				[]models.QueueStatus{models.QueueWaiting, models.QueueCalled, models.QueueInConsultation}).
			Count(&activeCount)

		entry = models.QueueEntry{
			OrganizationID: org.ID,
			BranchID:       appt.BranchID,
			DoctorID:       appt.DoctorID,
			AppointmentID:  appt.ID,
			PatientID:      appt.PatientID,
			QueueDate:      queueDate,
			TokenNumber:    maxToken + 1,
			Position:       int(activeCount) + 1,
			Status:         models.QueueWaiting,
			CheckedInAt:    time.Now(),
		}
		if err := tx.Create(&entry).Error; err != nil {
			return err
		}

		prev := appt.Status
		appt.Status = models.ApptWaiting
		if err := tx.Save(&appt).Error; err != nil {
			return err
		}

		_ = tx.Create(&models.AppointmentHistory{
			OrganizationID:  org.ID,
			AppointmentID:   appt.ID,
			FromStatus:      prev,
			ToStatus:        models.ApptWaiting,
			ChangedByUserID: actorUserID,
			Note:            fmt.Sprintf("Checked in (Token #%d)", entry.TokenNumber),
		}).Error

		RecordAudit(tx, &org.ID, actorUserID, "queue.checked_in", "queue_entry", entry.ID, map[string]any{
			"appointment_id": appt.ID,
			"token_number":   entry.TokenNumber,
			"position":       entry.Position,
		})

		if appt.Patient.UserID != nil {
			CreateNotification(tx, org.ID, *appt.Patient.UserID, "queue.checked_in",
				fmt.Sprintf("Checked In — Token #%d", entry.TokenNumber),
				fmt.Sprintf("You are in queue at position #%d.", entry.Position),
			)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}
	return &entry, nil
}

func recalculateWaitingPositions(tx *gorm.DB, orgID, branchID, doctorID uint, queueDate string) error {
	var waiting []models.QueueEntry
	if err := tx.Where(
		"organization_id = ? AND branch_id = ? AND doctor_id = ? AND queue_date = ? AND status = ?",
		orgID, branchID, doctorID, queueDate, models.QueueWaiting,
	).Order("position ASC, id ASC").Find(&waiting).Error; err != nil {
		return err
	}

	for i, q := range waiting {
		newPos := i + 1
		if q.Position != newPos {
			if err := tx.Model(&models.QueueEntry{}).Where("id = ?", q.ID).Update("position", newPos).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func CallNextPatient(db *gorm.DB, org models.Organization, doctorID, branchID uint, actorUserID uint) (*models.QueueEntry, error) {
	var called models.QueueEntry

	err := database.WithTenantTx(db, org.ID, func(tx *gorm.DB) error {
		var branch models.Branch
		if err := tx.Where("id = ? AND organization_id = ?", branchID, org.ID).First(&branch).Error; err != nil {
			return fmt.Errorf("branch not found")
		}
		tz := branch.Timezone
		if tz == "" {
			tz = org.Timezone
		}
		queueDate := time.Now().In(loadLocation(tz)).Format("2006-01-02")

		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("Patient").
			Where("organization_id = ? AND branch_id = ? AND doctor_id = ? AND queue_date = ? AND status = ?",
				org.ID, branchID, doctorID, queueDate, models.QueueWaiting).
			Order("position ASC, id ASC").
			First(&called).Error; err != nil {
			return fmt.Errorf("no waiting patients in queue")
		}

		now := time.Now()
		called.Status = models.QueueCalled
		called.CalledAt = &now
		if err := tx.Save(&called).Error; err != nil {
			return err
		}

		if err := recalculateWaitingPositions(tx, org.ID, branchID, doctorID, queueDate); err != nil {
			return err
		}

		RecordAudit(tx, &org.ID, actorUserID, "queue.called_next", "queue_entry", called.ID, map[string]any{
			"token_number": called.TokenNumber,
		})

		if called.Patient.UserID != nil {
			CreateNotification(tx, org.ID, *called.Patient.UserID, "queue.called",
				fmt.Sprintf("Token #%d — It's Your Turn", called.TokenNumber),
				"Please proceed to the consultation room.",
			)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}
	return &called, nil
}

func StartConsultation(db *gorm.DB, org models.Organization, queueID, actorUserID uint) (*models.QueueEntry, error) {
	var entry models.QueueEntry
	err := database.WithTenantTx(db, org.ID, func(tx *gorm.DB) error {
		var apptID uint
		if err := tx.Model(&models.QueueEntry{}).
			Where("id = ? AND organization_id = ?", queueID, org.ID).
			Pluck("appointment_id", &apptID).Error; err != nil || apptID == 0 {
			return fmt.Errorf("queue entry not found")
		}

		var appt models.Appointment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND organization_id = ?", apptID, org.ID).
			First(&appt).Error; err != nil {
			return fmt.Errorf("appointment not found")
		}

		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND organization_id = ?", queueID, org.ID).
			First(&entry).Error; err != nil {
			return fmt.Errorf("queue entry not found")
		}
		if entry.Status != models.QueueWaiting && entry.Status != models.QueueCalled {
			return fmt.Errorf("cannot start consultation from status %s", entry.Status)
		}
		if !CanTransition(appt.Status, models.ApptInConsultation) {
			return fmt.Errorf("cannot start consultation from appointment status %s", appt.Status)
		}

		now := time.Now()
		entry.Status = models.QueueInConsultation
		entry.StartedAt = &now
		if err := tx.Save(&entry).Error; err != nil {
			return err
		}

		prevApptStatus := appt.Status
		if err := tx.Model(&models.Appointment{}).
			Where("id = ? AND organization_id = ?", entry.AppointmentID, org.ID).
			Update("status", models.ApptInConsultation).Error; err != nil {
			return err
		}

		_ = tx.Create(&models.AppointmentHistory{
			OrganizationID:  org.ID,
			AppointmentID:   entry.AppointmentID,
			FromStatus:      prevApptStatus,
			ToStatus:        models.ApptInConsultation,
			ChangedByUserID: actorUserID,
			Note:            "Consultation started",
		}).Error

		RecordAudit(tx, &org.ID, actorUserID, "queue.consultation_started", "queue_entry", entry.ID, nil)
		return recalculateWaitingPositions(tx, org.ID, entry.BranchID, entry.DoctorID, entry.QueueDate)
	})
	if err != nil {
		return nil, err
	}
	return &entry, nil
}

func CompleteConsultation(db *gorm.DB, org models.Organization, queueID, actorUserID uint) (*models.QueueEntry, error) {
	var entry models.QueueEntry
	err := database.WithTenantTx(db, org.ID, func(tx *gorm.DB) error {
		var apptID uint
		if err := tx.Model(&models.QueueEntry{}).
			Where("id = ? AND organization_id = ?", queueID, org.ID).
			Pluck("appointment_id", &apptID).Error; err != nil || apptID == 0 {
			return fmt.Errorf("queue entry not found")
		}

		var appt models.Appointment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND organization_id = ?", apptID, org.ID).
			First(&appt).Error; err != nil {
			return fmt.Errorf("appointment not found")
		}

		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("Patient").
			Where("id = ? AND organization_id = ?", queueID, org.ID).
			First(&entry).Error; err != nil {
			return fmt.Errorf("queue entry not found")
		}
		if entry.Status != models.QueueInConsultation && entry.Status != models.QueueCalled && entry.Status != models.QueueWaiting {
			return fmt.Errorf("cannot complete consultation from status %s", entry.Status)
		}
		if !CanTransition(appt.Status, models.ApptCompleted) {
			return fmt.Errorf("cannot complete consultation from appointment status %s", appt.Status)
		}

		now := time.Now()
		entry.Status = models.QueueCompleted
		entry.CompletedAt = &now
		if err := tx.Save(&entry).Error; err != nil {
			return err
		}

		prevApptStatus := appt.Status
		if err := tx.Model(&models.Appointment{}).
			Where("id = ? AND organization_id = ?", entry.AppointmentID, org.ID).
			Update("status", models.ApptCompleted).Error; err != nil {
			return err
		}

		_ = tx.Create(&models.AppointmentHistory{
			OrganizationID:  org.ID,
			AppointmentID:   entry.AppointmentID,
			FromStatus:      prevApptStatus,
			ToStatus:        models.ApptCompleted,
			ChangedByUserID: actorUserID,
			Note:            "Consultation completed",
		}).Error

		RecordAudit(tx, &org.ID, actorUserID, "queue.consultation_completed", "queue_entry", entry.ID, nil)
		return recalculateWaitingPositions(tx, org.ID, entry.BranchID, entry.DoctorID, entry.QueueDate)
	})
	if err != nil {
		return nil, err
	}
	return &entry, nil
}

func UpdateQueueStatus(db *gorm.DB, org models.Organization, queueID uint, newStatus models.QueueStatus, actorUserID uint) (*models.QueueEntry, error) {
	if newStatus != models.QueueSkipped && newStatus != models.QueueNoShow {
		return nil, fmt.Errorf("unsupported queue transition to %s", newStatus)
	}

	var entry models.QueueEntry
	err := database.WithTenantTx(db, org.ID, func(tx *gorm.DB) error {
		var apptID uint
		if err := tx.Model(&models.QueueEntry{}).
			Where("id = ? AND organization_id = ?", queueID, org.ID).
			Pluck("appointment_id", &apptID).Error; err != nil || apptID == 0 {
			return fmt.Errorf("queue entry not found")
		}

		var appt models.Appointment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND organization_id = ?", apptID, org.ID).
			First(&appt).Error; err != nil {
			return fmt.Errorf("appointment not found")
		}

		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND organization_id = ?", queueID, org.ID).
			First(&entry).Error; err != nil {
			return fmt.Errorf("queue entry not found")
		}
		if entry.Status != models.QueueWaiting && entry.Status != models.QueueCalled {
			return fmt.Errorf("cannot mark queue entry as %s from status %s", newStatus, entry.Status)
		}
		if newStatus == models.QueueNoShow && !CanTransition(appt.Status, models.ApptNoShow) {
			return fmt.Errorf("cannot mark no-show from appointment status %s", appt.Status)
		}

		entry.Status = newStatus
		if err := tx.Save(&entry).Error; err != nil {
			return err
		}

		if newStatus == models.QueueNoShow {
			_ = tx.Model(&models.Appointment{}).
				Where("id = ? AND organization_id = ?", entry.AppointmentID, org.ID).
				Update("status", models.ApptNoShow).Error
		}

		RecordAudit(tx, &org.ID, actorUserID, "queue.status_"+string(newStatus), "queue_entry", entry.ID, nil)
		return recalculateWaitingPositions(tx, org.ID, entry.BranchID, entry.DoctorID, entry.QueueDate)
	})
	if err != nil {
		return nil, err
	}
	return &entry, nil
}
