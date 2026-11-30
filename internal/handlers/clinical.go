package handlers

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"project/internal/database"
	"project/internal/models"
	"project/internal/observability"
	"project/internal/services"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func parsePagination(c *fiber.Ctx) (int, int) {
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

type ClinicalHandler struct {
	DB *gorm.DB
}

// --- Public Discovery ---

func (h *ClinicalHandler) ListPublicOrganizations(c *fiber.Ctx) error {
	var orgs []models.Organization
	if err := h.DB.Where("status = ?", models.OrgStatusActive).
		Order("name ASC").Find(&orgs).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch organizations"})
	}
	for i := range orgs {
		_ = database.WithTenantTx(h.DB, orgs[i].ID, func(tx *gorm.DB) error {
			if err := tx.Where("organization_id = ? AND is_active = ?", orgs[i].ID, true).Order("id ASC").Find(&orgs[i].Branches).Error; err != nil {
				return err
			}
			return tx.Where("organization_id = ?", orgs[i].ID).Order("id ASC").Find(&orgs[i].Departments).Error
		})
	}
	return c.JSON(fiber.Map{"organizations": orgs})
}

func (h *ClinicalHandler) ListPublicOrgDoctors(c *fiber.Ctx) error {
	orgID := c.Params("orgId")
	var org models.Organization
	if err := h.DB.Where("id = ? AND status = ?", orgID, models.OrgStatusActive).First(&org).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Organization not found"})
	}

	var doctors []models.OrgDoctor
	err := database.WithTenantTx(h.DB, org.ID, func(tx *gorm.DB) error {
		_ = tx.Where("organization_id = ? AND is_active = ?", org.ID, true).Order("id ASC").Find(&org.Branches).Error
		q := tx.Preload("User").Preload("Department").Preload("Branches").
			Where("org_doctors.organization_id = ? AND org_doctors.is_active = ?", org.ID, true)
		if branchID := strings.TrimSpace(c.Query("branch_id")); branchID != "" {
			q = q.Joins("JOIN doctor_branches db ON db.org_doctor_id = org_doctors.id").
				Where("db.branch_id = ?", branchID)
		}
		return q.Find(&doctors).Error
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch doctors"})
	}
	return c.JSON(fiber.Map{"doctors": doctors, "organization": org})
}

func (h *ClinicalHandler) GetDoctorAvailableSlots(c *fiber.Ctx) error {
	orgID, _ := strconv.ParseUint(c.Params("orgId"), 10, 64)
	doctorID, _ := strconv.ParseUint(c.Params("doctorId"), 10, 64)
	branchID, _ := strconv.ParseUint(c.Query("branch_id"), 10, 64)
	dateStr := strings.TrimSpace(c.Query("date"))

	if orgID == 0 || doctorID == 0 || branchID == 0 || dateStr == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "orgId, doctorId, branch_id, and date (YYYY-MM-DD) are required"})
	}

	var org models.Organization
	if err := h.DB.Where("id = ? AND status = ?", orgID, models.OrgStatusActive).First(&org).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Organization not found"})
	}

	var res *services.SlotAvailabilityResult
	err := database.WithTenantTx(h.DB, org.ID, func(tx *gorm.DB) error {
		_ = tx.Where("organization_id = ? AND is_active = ?", org.ID, true).Order("id ASC").Find(&org.Branches).Error
		var slotErr error
		res, slotErr = services.CalculateAvailableSlotsWithReason(tx, org, uint(doctorID), uint(branchID), dateStr)
		return slotErr
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"slots": res.Slots, "reason": res.Reason, "date": dateStr})
}

// JoinOrganizationAsPatient lets an authenticated user join an active org as a patient.
func (h *ClinicalHandler) JoinOrganizationAsPatient(c *fiber.Ctx) error {
	user := c.Locals("user").(models.User)
	var body struct {
		OrganizationID uint `json:"organization_id"`
	}
	if err := c.BodyParser(&body); err != nil || body.OrganizationID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "organization_id is required"})
	}

	var org models.Organization
	if err := h.DB.Where("id = ? AND status = ?", body.OrganizationID, models.OrgStatusActive).First(&org).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Organization not found"})
	}

	var membership models.OrganizationMembership
	err := database.WithTenantTx(h.DB, org.ID, func(tx *gorm.DB) error {
		// Serialize concurrent enrollment for the same user
		var lockedUser models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&lockedUser, user.ID).Error; err != nil {
			return err
		}

		if err := tx.Where("organization_id = ? AND user_id = ?", org.ID, user.ID).First(&membership).Error; err == gorm.ErrRecordNotFound {
			membership = models.OrganizationMembership{
				OrganizationID: org.ID,
				UserID:         user.ID,
				Role:           models.RolePatient,
				Status:         "active",
			}
			if err := tx.Create(&membership).Error; err != nil {
				return err
			}
		}
		var pat models.OrgPatient
		if err := tx.Where("organization_id = ? AND user_id = ?", org.ID, user.ID).First(&pat).Error; err == gorm.ErrRecordNotFound {
			if err := tx.Create(&models.OrgPatient{
				OrganizationID: org.ID,
				UserID:         &user.ID,
				Name:           user.Name,
				Email:          user.Email,
				Phone:          user.Phone,
				Status:         "active",
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to join organization"})
	}
	return c.JSON(fiber.Map{"message": "Joined organization", "membership": membership})
}

// --- Doctors & Schedules ---

func (h *ClinicalHandler) ListOrgDoctors(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	var doctors []models.OrgDoctor
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Preload("User").Preload("Department").Preload("Branches").
			Where("organization_id = ?", orgID).Order("id ASC").Find(&doctors).Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch doctors"})
	}
	return c.JSON(fiber.Map{"doctors": doctors})
}

func (h *ClinicalHandler) ListDoctorSchedules(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	doctorID := c.Params("doctorId")
	var schedules []models.DoctorSchedule
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Preload("Branch").Preload("Breaks").
			Where("organization_id = ? AND doctor_id = ?", orgID, doctorID).
			Order("day_of_week ASC, start_time ASC").Find(&schedules).Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch schedules"})
	}
	return c.JSON(fiber.Map{"schedules": schedules})
}

func (h *ClinicalHandler) CreateDoctorSchedule(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)
	actorRole := c.Locals("org_role").(models.OrgRole)
	doctorID, _ := strconv.ParseUint(c.Params("doctorId"), 10, 64)

	var body struct {
		BranchID            uint   `json:"branch_id"`
		DayOfWeek           int    `json:"day_of_week"`
		StartTime           string `json:"start_time"`
		EndTime             string `json:"end_time"`
		SlotDurationMinutes int    `json:"slot_duration_minutes"`
		Breaks              []struct {
			StartTime string `json:"start_time"`
			EndTime   string `json:"end_time"`
			Label     string `json:"label"`
		} `json:"breaks"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if body.BranchID == 0 || body.DayOfWeek < 0 || body.DayOfWeek > 6 || body.StartTime == "" || body.EndTime == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "branch_id, day_of_week (0-6), start_time, and end_time are required"})
	}

	var schedule *models.DoctorSchedule
	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		var doc models.OrgDoctor
		if err := tx.Where("id = ? AND organization_id = ?", doctorID, orgID).First(&doc).Error; err != nil {
			return fiber.NewError(fiber.StatusNotFound, "Doctor not found in organization")
		}
		if actorRole == models.RoleDoctor && doc.UserID != actorID {
			return fiber.NewError(fiber.StatusForbidden, "Doctors can only manage their own schedule")
		}

		var branch models.Branch
		if err := tx.Where("id = ? AND organization_id = ?", body.BranchID, orgID).First(&branch).Error; err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "Branch does not belong to organization")
		}

		slotMins := body.SlotDurationMinutes
		if slotMins <= 0 {
			slotMins = doc.AvgConsultMinutes
		}
		if slotMins <= 0 {
			slotMins = 15
		}

		created, err := services.ValidateAndCreateSchedule(tx, services.CreateScheduleInput{
			OrganizationID:      orgID,
			DoctorID:            doc.ID,
			BranchID:            body.BranchID,
			DayOfWeek:           body.DayOfWeek,
			StartTime:           body.StartTime,
			EndTime:             body.EndTime,
			SlotDurationMinutes: slotMins,
			Breaks: []struct {
				StartTime string
				EndTime   string
				Label     string
			}(body.Breaks),
		})
		if err != nil {
			return err
		}
		schedule = created
		services.RecordAudit(tx, &orgID, actorID, "schedule.created", "doctor_schedule", schedule.ID, map[string]any{
			"doctor_id":   doc.ID,
			"branch_id":   body.BranchID,
			"day_of_week": body.DayOfWeek,
		})
		return tx.Preload("Branch").Preload("Breaks").First(schedule, schedule.ID).Error
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		status := fiber.StatusInternalServerError
		if errors.Is(err, services.ErrScheduleConflict) {
			status = fiber.StatusConflict
		} else if errors.Is(err, services.ErrScheduleInvalid) {
			status = fiber.StatusBadRequest
		}
		return c.Status(status).JSON(fiber.Map{"error": err.Error()})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"schedule": schedule})
}

func (h *ClinicalHandler) UpdateDoctorSchedule(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)
	actorRole := c.Locals("org_role").(models.OrgRole)
	scheduleID, _ := strconv.ParseUint(c.Params("scheduleId"), 10, 64)

	var body struct {
		BranchID            uint   `json:"branch_id"`
		DayOfWeek           int    `json:"day_of_week"`
		StartTime           string `json:"start_time"`
		EndTime             string `json:"end_time"`
		SlotDurationMinutes int    `json:"slot_duration_minutes"`
		Breaks              []struct {
			StartTime string `json:"start_time"`
			EndTime   string `json:"end_time"`
			Label     string `json:"label"`
		} `json:"breaks"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	var breaks []struct {
		StartTime string
		EndTime   string
		Label     string
	}
	for _, b := range body.Breaks {
		breaks = append(breaks, struct {
			StartTime string
			EndTime   string
			Label     string
		}{StartTime: b.StartTime, EndTime: b.EndTime, Label: b.Label})
	}

	var updated *models.DoctorSchedule
	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		var existing models.DoctorSchedule
		if err := tx.Where("id = ? AND organization_id = ?", scheduleID, orgID).First(&existing).Error; err != nil {
			return fiber.NewError(fiber.StatusNotFound, "Schedule not found")
		}
		if actorRole == models.RoleDoctor {
			var doc models.OrgDoctor
			if err := tx.Where("id = ? AND organization_id = ? AND user_id = ?", existing.DoctorID, orgID, actorID).First(&doc).Error; err != nil {
				return fiber.NewError(fiber.StatusForbidden, "Doctors can only update their own schedules")
			}
		}

		var uErr error
		updated, uErr = services.ValidateAndUpdateSchedule(tx, uint(scheduleID), services.CreateScheduleInput{
			OrganizationID:      orgID,
			DoctorID:            existing.DoctorID,
			BranchID:            body.BranchID,
			DayOfWeek:           body.DayOfWeek,
			StartTime:           body.StartTime,
			EndTime:             body.EndTime,
			SlotDurationMinutes: body.SlotDurationMinutes,
			Breaks:              breaks,
		})
		if uErr != nil {
			return uErr
		}
		services.RecordAudit(tx, &orgID, actorID, "schedule.updated", "doctor_schedule", updated.ID, map[string]any{
			"schedule_id": updated.ID,
			"day_of_week": updated.DayOfWeek,
			"start_time":  updated.StartTime,
			"end_time":    updated.EndTime,
		})
		return tx.Preload("Branch").Preload("Breaks").First(updated, updated.ID).Error
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		status := fiber.StatusInternalServerError
		if errors.Is(err, services.ErrScheduleConflict) {
			status = fiber.StatusConflict
		} else if errors.Is(err, services.ErrScheduleInvalid) {
			status = fiber.StatusBadRequest
		}
		return c.Status(status).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"schedule": updated})
}

func (h *ClinicalHandler) DeleteDoctorSchedule(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)
	actorRole := c.Locals("org_role").(models.OrgRole)
	scheduleID := c.Params("scheduleId")

	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		var sched models.DoctorSchedule
		if err := tx.Where("id = ? AND organization_id = ?", scheduleID, orgID).First(&sched).Error; err != nil {
			return fiber.NewError(fiber.StatusNotFound, "Schedule not found")
		}
		if actorRole == models.RoleDoctor {
			var doc models.OrgDoctor
			if err := tx.Where("id = ? AND organization_id = ? AND user_id = ?", sched.DoctorID, orgID, actorID).First(&doc).Error; err != nil {
				return fiber.NewError(fiber.StatusForbidden, "Doctors can only delete their own schedules")
			}
		}
		if err := tx.Delete(&sched).Error; err != nil {
			return err
		}
		services.RecordAudit(tx, &orgID, actorID, "schedule.deleted", "doctor_schedule", sched.ID, map[string]any{"schedule_id": scheduleID})
		return nil
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to delete schedule"})
	}
	return c.JSON(fiber.Map{"message": "Schedule deleted"})
}

func (h *ClinicalHandler) ListScheduleExceptions(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	doctorID := c.Params("doctorId")
	var exceptions []models.ScheduleException
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Where("organization_id = ? AND doctor_id = ?", orgID, doctorID).
			Order("exception_date DESC").Find(&exceptions).Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch exceptions"})
	}
	return c.JSON(fiber.Map{"exceptions": exceptions})
}

func (h *ClinicalHandler) CreateScheduleException(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)
	actorRole := c.Locals("org_role").(models.OrgRole)
	doctorID, _ := strconv.ParseUint(c.Params("doctorId"), 10, 64)

	var body struct {
		BranchID      *uint                `json:"branch_id"`
		ExceptionDate string               `json:"exception_date"`
		Type          models.ExceptionType `json:"type"`
		StartTime     string               `json:"start_time"`
		EndTime       string               `json:"end_time"`
		Reason        string               `json:"reason"`
	}
	if err := c.BodyParser(&body); err != nil || body.ExceptionDate == "" || body.Type == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "exception_date and type are required"})
	}

	var ex models.ScheduleException
	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		var doc models.OrgDoctor
		if err := tx.Where("id = ? AND organization_id = ?", doctorID, orgID).First(&doc).Error; err != nil {
			return fiber.NewError(fiber.StatusNotFound, "Doctor not found in organization")
		}
		if actorRole == models.RoleDoctor && doc.UserID != actorID {
			return fiber.NewError(fiber.StatusForbidden, "Doctors can only manage their own exceptions")
		}
		ex = models.ScheduleException{
			OrganizationID: orgID,
			DoctorID:       doc.ID,
			BranchID:       body.BranchID,
			ExceptionDate:  body.ExceptionDate,
			Type:           body.Type,
			StartTime:      body.StartTime,
			EndTime:        body.EndTime,
			Reason:         body.Reason,
		}
		if err := tx.Create(&ex).Error; err != nil {
			return err
		}
		services.RecordAudit(tx, &orgID, actorID, "schedule_exception.created", "schedule_exception", ex.ID, map[string]any{
			"doctor_id": doc.ID,
			"date":      body.ExceptionDate,
			"type":      body.Type,
		})
		return nil
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create schedule exception"})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"exception": ex})
}

// --- Patients ---

func (h *ClinicalHandler) ListOrgPatients(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	limit, offset := parsePagination(c)
	var patients []models.OrgPatient
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Where("organization_id = ?", orgID).Order("id DESC").Limit(limit).Offset(offset).Find(&patients).Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch patients"})
	}
	return c.JSON(fiber.Map{"patients": patients, "limit": limit, "offset": offset})
}

func (h *ClinicalHandler) CreateOrgPatient(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)

	var body struct {
		Name        string `json:"name"`
		Email       string `json:"email"`
		Phone       string `json:"phone"`
		DateOfBirth string `json:"date_of_birth"`
		Gender      string `json:"gender"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Patient name is required"})
	}

	pat := models.OrgPatient{
		OrganizationID: orgID,
		Name:           strings.TrimSpace(body.Name),
		Email:          strings.TrimSpace(strings.ToLower(body.Email)),
		Phone:          strings.TrimSpace(body.Phone),
		DateOfBirth:    body.DateOfBirth,
		Gender:         body.Gender,
		Status:         "active",
	}
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		if err := tx.Create(&pat).Error; err != nil {
			return err
		}
		services.RecordAudit(tx, &orgID, actorID, "patient.created", "org_patient", pat.ID, map[string]any{"name": pat.Name})
		return nil
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to register patient"})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"patient": pat})
}

func (h *ClinicalHandler) GetOrgPatient(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	patientID := c.Params("patientId")
	var pat models.OrgPatient
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Where("id = ? AND organization_id = ?", patientID, orgID).First(&pat).Error
	}); err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Patient not found"})
	}
	return c.JSON(fiber.Map{"patient": pat})
}

// --- Appointments ---

func (h *ClinicalHandler) ListAppointments(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	userID := c.Locals("user_id").(uint)
	role := c.Locals("org_role").(models.OrgRole)
	limit, offset := parsePagination(c)

	var appointments []models.Appointment
	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		q := tx.Preload("Branch").Preload("Department").Preload("Doctor.User").Preload("Patient").Preload("QueueEntry").
			Where("organization_id = ?", orgID)

		if role == models.RolePatient {
			var pat models.OrgPatient
			if err := tx.Where("organization_id = ? AND user_id = ?", orgID, userID).First(&pat).Error; err != nil {
				appointments = []models.Appointment{}
				return nil
			}
			q = q.Where("patient_id = ?", pat.ID)
		} else if role == models.RoleDoctor {
			var doc models.OrgDoctor
			if err := tx.Where("organization_id = ? AND user_id = ?", orgID, userID).First(&doc).Error; err != nil {
				appointments = []models.Appointment{}
				return nil
			}
			q = q.Where("doctor_id = ?", doc.ID)
		}
		return q.Order("start_at DESC").Limit(limit).Offset(offset).Find(&appointments).Error
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch appointments"})
	}
	return c.JSON(fiber.Map{"appointments": appointments, "limit": limit, "offset": offset})
}

func (h *ClinicalHandler) BookAppointment(c *fiber.Ctx) error {
	org := c.Locals("organization").(models.Organization)
	userID := c.Locals("user_id").(uint)
	role := c.Locals("org_role").(models.OrgRole)

	var body struct {
		BranchID     uint   `json:"branch_id"`
		DepartmentID *uint  `json:"department_id"`
		DoctorID     uint   `json:"doctor_id"`
		PatientID    uint   `json:"patient_id"`
		StartAt      string `json:"start_at"`
		Notes        string `json:"notes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	startAt, err := time.Parse(time.RFC3339, body.StartAt)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "start_at must be valid RFC3339 timestamp"})
	}

	patientID := body.PatientID
	if role == models.RolePatient {
		var pat models.OrgPatient
		if err := database.WithTenantTx(h.DB, org.ID, func(tx *gorm.DB) error {
			return tx.Where("organization_id = ? AND user_id = ?", org.ID, userID).First(&pat).Error
		}); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Patient profile not found in organization"})
		}
		patientID = pat.ID
	} else if patientID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "patient_id is required"})
	}

	appt, err := services.BookAppointment(h.DB, org, userID, role, services.BookAppointmentInput{
		BranchID:       body.BranchID,
		DepartmentID:   body.DepartmentID,
		DoctorID:       body.DoctorID,
		PatientID:      patientID,
		StartAt:        startAt,
		Notes:          body.Notes,
		IdempotencyKey: strings.TrimSpace(c.Get("Idempotency-Key")),
	})
	if err != nil {
		status := fiber.StatusBadRequest
		if errors.Is(err, services.ErrSlotUnavailable) {
			status = fiber.StatusConflict
			observability.GlobalMetrics.BookingConflictTotal.Add(1)
		} else if errors.Is(err, services.ErrIdempotencyConflict) {
			status = fiber.StatusConflict
		}
		return c.Status(status).JSON(fiber.Map{"error": err.Error()})
	}

	observability.GlobalMetrics.BookingSuccessTotal.Add(1)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"message": "Appointment booked", "appointment": appt})
}

func (h *ClinicalHandler) TransitionAppointment(c *fiber.Ctx) error {
	org := c.Locals("organization").(models.Organization)
	userID := c.Locals("user_id").(uint)
	role := c.Locals("org_role").(models.OrgRole)
	apptID, _ := strconv.ParseUint(c.Params("appointmentId"), 10, 64)

	var body struct {
		Status models.AppointmentStatus `json:"status"`
		Note   string                   `json:"note"`
	}
	if err := c.BodyParser(&body); err != nil || body.Status == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "status is required"})
	}

	appt, err := services.TransitionAppointment(h.DB, org, uint(apptID), body.Status, userID, role, body.Note)
	if err != nil {
		code := fiber.StatusBadRequest
		if errors.Is(err, services.ErrForbiddenAction) {
			code = fiber.StatusForbidden
		}
		return c.Status(code).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"message": "Appointment updated", "appointment": appt})
}

func (h *ClinicalHandler) RescheduleAppointment(c *fiber.Ctx) error {
	org := c.Locals("organization").(models.Organization)
	userID := c.Locals("user_id").(uint)
	role := c.Locals("org_role").(models.OrgRole)
	apptID, _ := strconv.ParseUint(c.Params("appointmentId"), 10, 64)

	var body struct {
		StartAt string `json:"start_at"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	startAt, err := time.Parse(time.RFC3339, body.StartAt)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "start_at must be valid RFC3339 timestamp"})
	}

	newAppt, err := services.RescheduleAppointment(h.DB, org, uint(apptID), startAt, userID, role)
	if err != nil {
		code := fiber.StatusBadRequest
		if errors.Is(err, services.ErrSlotUnavailable) {
			code = fiber.StatusConflict
		} else if errors.Is(err, services.ErrForbiddenAction) {
			code = fiber.StatusForbidden
		}
		return c.Status(code).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"message": "Appointment rescheduled", "appointment": newAppt})
}

func (h *ClinicalHandler) GetAppointmentHistory(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	userID := c.Locals("user_id").(uint)
	role := c.Locals("org_role").(models.OrgRole)
	apptID := c.Params("appointmentId")

	var history []models.AppointmentHistory
	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		var appt models.Appointment
		if err := tx.Preload("Patient").Preload("Doctor").
			Where("id = ? AND organization_id = ?", apptID, orgID).First(&appt).Error; err != nil {
			return fiber.NewError(fiber.StatusNotFound, "Appointment not found")
		}
		if role == models.RolePatient && (appt.Patient.UserID == nil || *appt.Patient.UserID != userID) {
			return fiber.NewError(fiber.StatusForbidden, "Access denied")
		}
		if role == models.RoleDoctor && appt.Doctor.UserID != userID {
			return fiber.NewError(fiber.StatusForbidden, "Access denied")
		}
		return tx.Where("organization_id = ? AND appointment_id = ?", orgID, appt.ID).
			Order("id ASC").Find(&history).Error
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch history"})
	}
	return c.JSON(fiber.Map{"history": history})
}

// --- Queue Management ---

func (h *ClinicalHandler) CheckIn(c *fiber.Ctx) error {
	org := c.Locals("organization").(models.Organization)
	userID := c.Locals("user_id").(uint)
	apptID, _ := strconv.ParseUint(c.Params("appointmentId"), 10, 64)

	entry, err := services.CheckInAppointment(h.DB, org, uint(apptID), userID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"message": "Patient checked in", "queue_entry": entry})
}

func (h *ClinicalHandler) ListQueues(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	userID := c.Locals("user_id").(uint)
	role := c.Locals("org_role").(models.OrgRole)
	limit, offset := parsePagination(c)

	var entries []models.QueueEntry
	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		q := tx.Preload("Doctor.User").Preload("Patient").Preload("Branch").
			Where("organization_id = ?", orgID)

		if doctorID := c.Query("doctor_id"); doctorID != "" {
			q = q.Where("doctor_id = ?", doctorID)
		}
		if branchID := c.Query("branch_id"); branchID != "" {
			q = q.Where("branch_id = ?", branchID)
		}
		if dateStr := c.Query("queue_date"); dateStr != "" {
			q = q.Where("queue_date = ?", dateStr)
		}

		if role == models.RolePatient {
			var pat models.OrgPatient
			if err := tx.Where("organization_id = ? AND user_id = ?", orgID, userID).First(&pat).Error; err != nil {
				entries = []models.QueueEntry{}
				return nil
			}
			q = q.Where("patient_id = ?", pat.ID)
		} else if role == models.RoleDoctor {
			var doc models.OrgDoctor
			if err := tx.Where("organization_id = ? AND user_id = ?", orgID, userID).First(&doc).Error; err != nil {
				entries = []models.QueueEntry{}
				return nil
			}
			q = q.Where("doctor_id = ?", doc.ID)
		}

		return q.Order("queue_date DESC, position ASC, id ASC").Limit(limit).Offset(offset).Find(&entries).Error
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch queues"})
	}
	return c.JSON(fiber.Map{"queues": entries, "limit": limit, "offset": offset})
}

func (h *ClinicalHandler) CallNext(c *fiber.Ctx) error {
	org := c.Locals("organization").(models.Organization)
	userID := c.Locals("user_id").(uint)
	role := c.Locals("org_role").(models.OrgRole)

	var body struct {
		DoctorID uint `json:"doctor_id"`
		BranchID uint `json:"branch_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if role == models.RoleDoctor {
		var doc models.OrgDoctor
		if err := database.WithTenantTx(h.DB, org.ID, func(tx *gorm.DB) error {
			return tx.Where("organization_id = ? AND user_id = ?", org.ID, userID).First(&doc).Error
		}); err == nil {
			body.DoctorID = doc.ID
		}
	}
	if body.DoctorID == 0 || body.BranchID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "doctor_id and branch_id are required"})
	}

	entry, err := services.CallNextPatient(h.DB, org, body.DoctorID, body.BranchID, userID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"message": "Next patient called", "queue_entry": entry})
}

func (h *ClinicalHandler) verifyDoctorQueueOwnership(c *fiber.Ctx, orgID uint, queueID uint64) error {
	role := c.Locals("org_role").(models.OrgRole)
	if role != models.RoleDoctor {
		return nil
	}
	userID := c.Locals("user_id").(uint)
	return database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		var doc models.OrgDoctor
		if err := tx.Where("organization_id = ? AND user_id = ?", orgID, userID).First(&doc).Error; err != nil {
			return fiber.NewError(fiber.StatusForbidden, "Doctor profile not found")
		}
		var entry models.QueueEntry
		if err := tx.Where("id = ? AND organization_id = ?", queueID, orgID).First(&entry).Error; err != nil {
			return fiber.NewError(fiber.StatusNotFound, "Queue entry not found")
		}
		if entry.DoctorID != doc.ID {
			return fiber.NewError(fiber.StatusForbidden, "Doctors can only manage their own queue entries")
		}
		return nil
	})
}

func (h *ClinicalHandler) StartConsultation(c *fiber.Ctx) error {
	org := c.Locals("organization").(models.Organization)
	userID := c.Locals("user_id").(uint)
	queueID, _ := strconv.ParseUint(c.Params("queueId"), 10, 64)

	if err := h.verifyDoctorQueueOwnership(c, org.ID, queueID); err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
	}

	entry, err := services.StartConsultation(h.DB, org, uint(queueID), userID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"message": "Consultation started", "queue_entry": entry})
}

func (h *ClinicalHandler) CompleteConsultation(c *fiber.Ctx) error {
	org := c.Locals("organization").(models.Organization)
	userID := c.Locals("user_id").(uint)
	queueID, _ := strconv.ParseUint(c.Params("queueId"), 10, 64)

	if err := h.verifyDoctorQueueOwnership(c, org.ID, queueID); err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
	}

	entry, err := services.CompleteConsultation(h.DB, org, uint(queueID), userID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"message": "Consultation completed", "queue_entry": entry})
}

func (h *ClinicalHandler) UpdateQueueEntryStatus(newStatus models.QueueStatus) fiber.Handler {
	return func(c *fiber.Ctx) error {
		org := c.Locals("organization").(models.Organization)
		userID := c.Locals("user_id").(uint)
		queueID, _ := strconv.ParseUint(c.Params("queueId"), 10, 64)

		if err := h.verifyDoctorQueueOwnership(c, org.ID, queueID); err != nil {
			if fe, ok := err.(*fiber.Error); ok {
				return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
			}
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
		}

		entry, err := services.UpdateQueueStatus(h.DB, org, uint(queueID), newStatus, userID)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}
		return c.JSON(fiber.Map{"message": "Queue updated", "queue_entry": entry})
	}
}

// --- Notifications ---

func (h *ClinicalHandler) ListNotifications(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	userID := c.Locals("user_id").(uint)
	var notifications []models.Notification
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Where("organization_id = ? AND user_id = ?", orgID, userID).
			Order("id DESC").Limit(50).Find(&notifications).Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch notifications"})
	}
	return c.JSON(fiber.Map{"notifications": notifications})
}

func (h *ClinicalHandler) MarkNotificationRead(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	userID := c.Locals("user_id").(uint)
	notifID := c.Params("notificationId")
	now := time.Now()
	var rowsAffected int64
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		res := tx.Model(&models.Notification{}).
			Where("id = ? AND organization_id = ? AND user_id = ?", notifID, orgID, userID).
			Update("read_at", &now)
		rowsAffected = res.RowsAffected
		return res.Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to mark notification read"})
	}
	if rowsAffected == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Notification not found"})
	}
	return c.JSON(fiber.Map{"message": "Notification marked as read"})
}
