package services

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"project/internal/database"
	"project/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrSlotUnavailable     = errors.New("selected time slot is no longer available")
	ErrInvalidTransition   = errors.New("invalid appointment status transition")
	ErrForbiddenAction     = errors.New("not authorized to perform this appointment action")
	ErrCutoffPassed        = errors.New("cancellation or rescheduling cutoff window has passed")
	ErrIdempotencyConflict = errors.New("idempotency key already used with a different request payload")
	errIdempotencyRace     = errors.New("idempotency key race")
)

var allowedTransitions = map[models.AppointmentStatus][]models.AppointmentStatus{
	models.ApptRequested:           {models.ApptPendingConfirmation, models.ApptConfirmed, models.ApptCancelled},
	models.ApptPendingConfirmation: {models.ApptConfirmed, models.ApptCancelled, models.ApptRescheduled},
	models.ApptConfirmed:           {models.ApptCheckedIn, models.ApptCancelled, models.ApptNoShow, models.ApptRescheduled},
	models.ApptCheckedIn:           {models.ApptWaiting, models.ApptInConsultation, models.ApptCancelled, models.ApptNoShow},
	models.ApptWaiting:             {models.ApptInConsultation, models.ApptCancelled, models.ApptNoShow},
	models.ApptInConsultation:      {models.ApptCompleted, models.ApptCancelled},
}

func CanTransition(from, to models.AppointmentStatus) bool {
	for _, next := range allowedTransitions[from] {
		if next == to {
			return true
		}
	}
	return false
}

type BookAppointmentInput struct {
	BranchID       uint
	DepartmentID   *uint
	DoctorID       uint
	PatientID      uint
	StartAt        time.Time
	Notes          string
	IdempotencyKey string
}

func computeIdempotencyHash(orgID, actorUserID uint, in BookAppointmentInput) string {
	var dept uint
	if in.DepartmentID != nil {
		dept = *in.DepartmentID
	}
	payload := fmt.Sprintf("%d|%d|%d|%d|%d|%d|%s|%s",
		orgID, actorUserID, in.BranchID, dept, in.DoctorID, in.PatientID,
		in.StartAt.UTC().Format(time.RFC3339Nano), strings.TrimSpace(in.Notes),
	)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func idempotencyMatches(existing models.Appointment, reqHash string, actorUserID uint, in BookAppointmentInput) bool {
	if existing.IdempotencyHash != "" {
		return existing.IdempotencyHash == reqHash
	}
	return existing.BookedByUserID == actorUserID &&
		existing.BranchID == in.BranchID &&
		existing.DoctorID == in.DoctorID &&
		existing.PatientID == in.PatientID &&
		existing.StartAt.UTC().Equal(in.StartAt.UTC())
}

func BookAppointment(db *gorm.DB, org models.Organization, actorUserID uint, actorRole models.OrgRole, in BookAppointmentInput) (*models.Appointment, error) {
	var created models.Appointment
	err := database.WithTenantTx(db, org.ID, func(tx *gorm.DB) error {
		appt, err := bookAppointmentTx(tx, org, actorUserID, actorRole, in)
		if err != nil {
			return err
		}
		created = *appt
		return nil
	})
	if errors.Is(err, errIdempotencyRace) && in.IdempotencyKey != "" {
		reqHash := computeIdempotencyHash(org.ID, actorUserID, in)
		var existing models.Appointment
		lookupErr := database.WithTenantTx(db, org.ID, func(tx *gorm.DB) error {
			return tx.Where("organization_id = ? AND idempotency_key = ?", org.ID, in.IdempotencyKey).
				First(&existing).Error
		})
		if lookupErr == nil {
			if !idempotencyMatches(existing, reqHash, actorUserID, in) {
				return nil, ErrIdempotencyConflict
			}
			return &existing, nil
		}
		return nil, ErrSlotUnavailable
	}
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func bookAppointmentTx(tx *gorm.DB, org models.Organization, actorUserID uint, actorRole models.OrgRole, in BookAppointmentInput) (*models.Appointment, error) {
	reqHash := ""
	if in.IdempotencyKey != "" {
		reqHash = computeIdempotencyHash(org.ID, actorUserID, in)
		var existing models.Appointment
		if err := tx.Where("organization_id = ? AND idempotency_key = ?", org.ID, in.IdempotencyKey).
			First(&existing).Error; err == nil {
			if !idempotencyMatches(existing, reqHash, actorUserID, in) {
				return nil, ErrIdempotencyConflict
			}
			return &existing, nil
		}
	}

	// Lock doctor row to serialize concurrent booking attempts for this doctor
	var doc models.OrgDoctor
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND organization_id = ? AND is_active = ?", in.DoctorID, org.ID, true).
		First(&doc).Error; err != nil {
		return nil, fmt.Errorf("doctor not found or inactive")
	}

	var pat models.OrgPatient
	if err := tx.Where("id = ? AND organization_id = ?", in.PatientID, org.ID).First(&pat).Error; err != nil {
		return nil, fmt.Errorf("patient not found in organization")
	}

	var branch models.Branch
	if err := tx.Where("id = ? AND organization_id = ? AND is_active = ?", in.BranchID, org.ID, true).
		First(&branch).Error; err != nil {
		return nil, fmt.Errorf("branch not found or inactive")
	}

	tz := branch.Timezone
	if tz == "" {
		tz = org.Timezone
	}
	loc := loadLocation(tz)
	dateStr := in.StartAt.In(loc).Format("2006-01-02")

	slots, err := CalculateAvailableSlots(tx, org, in.DoctorID, in.BranchID, dateStr)
	if err != nil {
		return nil, err
	}

	var matched *TimeSlot
	for i := range slots {
		if slots[i].StartAt.Equal(in.StartAt.UTC()) {
			matched = &slots[i]
			break
		}
	}
	if matched == nil {
		return nil, ErrSlotUnavailable
	}

	initialStatus := models.ApptConfirmed
	if !org.AutoConfirmAppointments && actorRole == models.RolePatient {
		initialStatus = models.ApptPendingConfirmation
	}

	deptID := in.DepartmentID
	if deptID == nil {
		deptID = doc.DepartmentID
	}

	var idemPtr *string
	if in.IdempotencyKey != "" {
		k := in.IdempotencyKey
		idemPtr = &k
	}

	created := models.Appointment{
		OrganizationID:  org.ID,
		BranchID:        in.BranchID,
		DepartmentID:    deptID,
		DoctorID:        in.DoctorID,
		PatientID:       in.PatientID,
		StartAt:         matched.StartAt,
		EndAt:           matched.EndAt,
		Status:          initialStatus,
		Notes:           in.Notes,
		BookedByUserID:  actorUserID,
		IdempotencyKey:  idemPtr,
		IdempotencyHash: reqHash,
	}
	if err := tx.Create(&created).Error; err != nil {
		if in.IdempotencyKey != "" && strings.Contains(err.Error(), "idx_appt_org_idempotency") {
			return nil, errIdempotencyRace
		}
		return nil, ErrSlotUnavailable
	}

	_ = tx.Create(&models.AppointmentHistory{
		OrganizationID:  org.ID,
		AppointmentID:   created.ID,
		FromStatus:      "",
		ToStatus:        initialStatus,
		ChangedByUserID: actorUserID,
		Note:            "Appointment booked",
	}).Error

	RecordAudit(tx, &org.ID, actorUserID, "appointment.booked", "appointment", created.ID, map[string]any{
		"doctor_id":  created.DoctorID,
		"patient_id": created.PatientID,
		"branch_id":  created.BranchID,
		"start_at":   created.StartAt,
	})

	if pat.UserID != nil {
		CreateNotification(tx, org.ID, *pat.UserID, "appointment."+string(initialStatus),
			"Appointment "+string(initialStatus),
			fmt.Sprintf("Your appointment on %s is %s.", matched.StartAt.In(loc).Format("Jan 2, 2006 15:04"), initialStatus),
		)
	}
	CreateNotification(tx, org.ID, doc.UserID, "appointment.booked",
		"New Appointment Booked",
		fmt.Sprintf("Patient %s booked for %s.", pat.Name, matched.StartAt.In(loc).Format("Jan 2, 2006 15:04")),
	)

	return &created, nil
}

func TransitionAppointment(db *gorm.DB, org models.Organization, apptID uint, toStatus models.AppointmentStatus, actorUserID uint, actorRole models.OrgRole, note string) (*models.Appointment, error) {
	var appt models.Appointment
	err := database.WithTenantTx(db, org.ID, func(tx *gorm.DB) error {
		updated, err := transitionAppointmentTx(tx, org, apptID, toStatus, actorUserID, actorRole, note)
		if err != nil {
			return err
		}
		appt = *updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &appt, nil
}

func transitionAppointmentTx(tx *gorm.DB, org models.Organization, apptID uint, toStatus models.AppointmentStatus, actorUserID uint, actorRole models.OrgRole, note string) (*models.Appointment, error) {
	var appt models.Appointment
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Patient").Preload("Doctor").
		Where("id = ? AND organization_id = ?", apptID, org.ID).
		First(&appt).Error; err != nil {
		return nil, fmt.Errorf("appointment not found")
	}

	if !CanTransition(appt.Status, toStatus) {
		return nil, ErrInvalidTransition
	}

	switch actorRole {
	case models.RolePatient:
		if appt.Patient.UserID == nil || *appt.Patient.UserID != actorUserID {
			return nil, ErrForbiddenAction
		}
		if toStatus != models.ApptCancelled && toStatus != models.ApptRescheduled {
			return nil, ErrForbiddenAction
		}
		if time.Until(appt.StartAt) < time.Duration(org.CancelCutoffMinutes)*time.Minute {
			return nil, ErrCutoffPassed
		}
	case models.RoleDoctor:
		if appt.Doctor.UserID != actorUserID {
			return nil, ErrForbiddenAction
		}
		if toStatus != models.ApptInConsultation && toStatus != models.ApptCompleted && toStatus != models.ApptNoShow && toStatus != models.ApptCancelled {
			return nil, ErrForbiddenAction
		}
	case models.RoleReceptionist, models.RoleOrgAdmin, models.RoleOrgOwner:
	default:
		return nil, ErrForbiddenAction
	}

	prev := appt.Status
	appt.Status = toStatus
	if toStatus == models.ApptCancelled && note != "" {
		appt.CancellationReason = note
	}
	if err := tx.Save(&appt).Error; err != nil {
		return nil, err
	}

	if toStatus == models.ApptCancelled || toStatus == models.ApptNoShow {
		qStatus := models.QueueCancelled
		if toStatus == models.ApptNoShow {
			qStatus = models.QueueNoShow
		}
		_ = tx.Model(&models.QueueEntry{}).
			Where("appointment_id = ? AND organization_id = ? AND status NOT IN ?", appt.ID, org.ID, []models.QueueStatus{models.QueueCompleted, models.QueueCancelled}).
			Update("status", qStatus).Error
	}

	_ = tx.Create(&models.AppointmentHistory{
		OrganizationID:  org.ID,
		AppointmentID:   appt.ID,
		FromStatus:      prev,
		ToStatus:        toStatus,
		ChangedByUserID: actorUserID,
		Note:            note,
	}).Error

	RecordAudit(tx, &org.ID, actorUserID, "appointment.status_changed", "appointment", appt.ID, map[string]any{
		"from": prev,
		"to":   toStatus,
		"note": note,
	})

	if appt.Patient.UserID != nil {
		CreateNotification(tx, org.ID, *appt.Patient.UserID, "appointment."+string(toStatus),
			"Appointment Updated",
			fmt.Sprintf("Your appointment status changed from %s to %s.", prev, toStatus),
		)
	}

	return &appt, nil
}

func RescheduleAppointment(db *gorm.DB, org models.Organization, apptID uint, newStartAt time.Time, actorUserID uint, actorRole models.OrgRole) (*models.Appointment, error) {
	var created models.Appointment
	err := database.WithTenantTx(db, org.ID, func(tx *gorm.DB) error {
		oldAppt, err := transitionAppointmentTx(tx, org, apptID, models.ApptRescheduled, actorUserID, actorRole, "Rescheduled to new time slot")
		if err != nil {
			return err
		}

		newAppt, err := bookAppointmentTx(tx, org, actorUserID, actorRole, BookAppointmentInput{
			BranchID:     oldAppt.BranchID,
			DepartmentID: oldAppt.DepartmentID,
			DoctorID:     oldAppt.DoctorID,
			PatientID:    oldAppt.PatientID,
			StartAt:      newStartAt,
			Notes:        oldAppt.Notes,
		})
		if err != nil {
			return err
		}

		if err := tx.Model(&models.Appointment{}).
			Where("id = ? AND organization_id = ?", newAppt.ID, org.ID).
			Update("rescheduled_from_id", oldAppt.ID).Error; err != nil {
			return err
		}
		newAppt.RescheduledFromID = &oldAppt.ID
		created = *newAppt
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}
