package handlers

import (
	"strings"

	"project/internal/database"
	"project/internal/models"
	"project/internal/services"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type OrgHandler struct {
	DB *gorm.DB
}

func (h *OrgHandler) GetSettings(c *fiber.Ctx) error {
	org := c.Locals("organization").(models.Organization)
	return c.JSON(fiber.Map{"organization": org})
}

func (h *OrgHandler) UpdateSettings(c *fiber.Ctx) error {
	org := c.Locals("organization").(models.Organization)
	actorID := c.Locals("user_id").(uint)

	var body struct {
		Name                    string `json:"name"`
		Timezone                string `json:"timezone"`
		BookingCutoffMinutes    *int   `json:"booking_cutoff_minutes"`
		CancelCutoffMinutes     *int   `json:"cancel_cutoff_minutes"`
		AutoConfirmAppointments *bool  `json:"auto_confirm_appointments"`
		DefaultSlotMinutes      *int   `json:"default_slot_minutes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	if strings.TrimSpace(body.Name) != "" {
		org.Name = strings.TrimSpace(body.Name)
	}
	if strings.TrimSpace(body.Timezone) != "" {
		org.Timezone = strings.TrimSpace(body.Timezone)
	}
	if body.BookingCutoffMinutes != nil && *body.BookingCutoffMinutes >= 0 {
		org.BookingCutoffMinutes = *body.BookingCutoffMinutes
	}
	if body.CancelCutoffMinutes != nil && *body.CancelCutoffMinutes >= 0 {
		org.CancelCutoffMinutes = *body.CancelCutoffMinutes
	}
	if body.AutoConfirmAppointments != nil {
		org.AutoConfirmAppointments = *body.AutoConfirmAppointments
	}
	if body.DefaultSlotMinutes != nil && *body.DefaultSlotMinutes >= 5 {
		org.DefaultSlotMinutes = *body.DefaultSlotMinutes
	}

	if err := h.DB.Save(&org).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to update settings"})
	}

	services.RecordAudit(h.DB, &org.ID, actorID, "organization.settings_updated", "organization", org.ID, nil)
	return c.JSON(fiber.Map{"message": "Organization settings updated", "organization": org})
}

func (h *OrgHandler) ListBranches(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	var branches []models.Branch
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Where("organization_id = ?", orgID).Order("id ASC").Find(&branches).Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to load branches"})
	}
	return c.JSON(fiber.Map{"branches": branches})
}

func (h *OrgHandler) CreateBranch(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)
	org := c.Locals("organization").(models.Organization)

	var body struct {
		Name     string `json:"name"`
		Address  string `json:"address"`
		Phone    string `json:"phone"`
		Timezone string `json:"timezone"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Branch name is required"})
	}

	tz := strings.TrimSpace(body.Timezone)
	if tz == "" {
		tz = org.Timezone
	}
	branch := models.Branch{
		OrganizationID: orgID,
		Name:           strings.TrimSpace(body.Name),
		Address:        strings.TrimSpace(body.Address),
		Phone:          strings.TrimSpace(body.Phone),
		Timezone:       tz,
		IsActive:       true,
	}
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		if err := tx.Create(&branch).Error; err != nil {
			return err
		}
		services.RecordAudit(tx, &orgID, actorID, "branch.created", "branch", branch.ID, map[string]any{"name": branch.Name})
		return nil
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create branch"})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"branch": branch})
}

func (h *OrgHandler) UpdateBranch(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)
	branchID := c.Params("branchId")

	var body struct {
		Name     string `json:"name"`
		Address  string `json:"address"`
		Phone    string `json:"phone"`
		Timezone string `json:"timezone"`
		IsActive *bool  `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	var branch models.Branch
	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND organization_id = ?", branchID, orgID).First(&branch).Error; err != nil {
			return fiber.NewError(fiber.StatusNotFound, "Branch not found")
		}
		if strings.TrimSpace(body.Name) != "" {
			branch.Name = strings.TrimSpace(body.Name)
		}
		if body.Address != "" {
			branch.Address = strings.TrimSpace(body.Address)
		}
		if body.Phone != "" {
			branch.Phone = strings.TrimSpace(body.Phone)
		}
		if body.Timezone != "" {
			branch.Timezone = strings.TrimSpace(body.Timezone)
		}
		if body.IsActive != nil {
			branch.IsActive = *body.IsActive
		}
		if err := tx.Save(&branch).Error; err != nil {
			return err
		}
		services.RecordAudit(tx, &orgID, actorID, "branch.updated", "branch", branch.ID, nil)
		return nil
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to update branch"})
	}
	return c.JSON(fiber.Map{"branch": branch})
}

func (h *OrgHandler) ListDepartments(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	var departments []models.Department
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Where("organization_id = ?", orgID).Order("id ASC").Find(&departments).Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to load departments"})
	}
	return c.JSON(fiber.Map{"departments": departments})
}

func (h *OrgHandler) CreateDepartment(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)

	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Department name is required"})
	}

	dept := models.Department{
		OrganizationID: orgID,
		Name:           strings.TrimSpace(body.Name),
		Description:    strings.TrimSpace(body.Description),
	}
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		if err := tx.Create(&dept).Error; err != nil {
			return err
		}
		services.RecordAudit(tx, &orgID, actorID, "department.created", "department", dept.ID, map[string]any{"name": dept.Name})
		return nil
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create department"})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"department": dept})
}

func (h *OrgHandler) ListMembers(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	var members []models.OrganizationMembership
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Preload("User").Preload("Branch").
			Where("organization_id = ?", orgID).Order("id ASC").Find(&members).Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to load members"})
	}
	return c.JSON(fiber.Map{"members": members})
}

func (h *OrgHandler) AddMember(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)
	actorRole := c.Locals("org_role").(models.OrgRole)

	var body struct {
		Name              string         `json:"name"`
		Email             string         `json:"email"`
		Phone             string         `json:"phone"`
		Password          string         `json:"password"`
		Role              models.OrgRole `json:"role"`
		BranchID          *uint          `json:"branch_id"`
		DepartmentID      *uint          `json:"department_id"`
		Specialization    string         `json:"specialization"`
		AvgConsultMinutes int            `json:"avg_consult_minutes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	email := strings.TrimSpace(strings.ToLower(body.Email))
	if email == "" || body.Role == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "email and role are required"})
	}
	if body.Role == models.RoleSuperAdmin || (body.Role == models.RoleOrgOwner && actorRole != models.RoleOrgOwner) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Cannot assign requested role"})
	}

	var membership models.OrganizationMembership
	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		if body.BranchID != nil {
			var b models.Branch
			if err := tx.Where("id = ? AND organization_id = ?", *body.BranchID, orgID).First(&b).Error; err != nil {
				return fiber.NewError(fiber.StatusBadRequest, "Branch does not belong to this organization")
			}
		}
		var user models.User
		if err := tx.Where("email = ?", email).First(&user).Error; err == gorm.ErrRecordNotFound {
			if strings.TrimSpace(body.Name) == "" || len(body.Password) < 6 {
				return fiber.NewError(fiber.StatusBadRequest, "name and password (min 6 chars) required for new user")
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			user = models.User{
				Name:         strings.TrimSpace(body.Name),
				Email:        email,
				Phone:        strings.TrimSpace(body.Phone),
				PasswordHash: string(hash),
				Status:       "active",
			}
			if err := tx.Create(&user).Error; err != nil {
				return err
			}
		}

		var existing models.OrganizationMembership
		if err := tx.Where("organization_id = ? AND user_id = ?", orgID, user.ID).First(&existing).Error; err == nil {
			return fiber.NewError(fiber.StatusConflict, "User is already a member of this organization")
		}

		membership = models.OrganizationMembership{
			OrganizationID: orgID,
			UserID:         user.ID,
			Role:           body.Role,
			BranchID:       body.BranchID,
			Status:         "active",
		}
		if err := tx.Create(&membership).Error; err != nil {
			return err
		}

		if body.Role == models.RoleDoctor {
			avg := body.AvgConsultMinutes
			if avg <= 0 {
				avg = 15
			}
			spec := strings.TrimSpace(body.Specialization)
			if spec == "" {
				spec = "General Practice"
			}
			doc := models.OrgDoctor{
				OrganizationID:    orgID,
				UserID:            user.ID,
				DepartmentID:      body.DepartmentID,
				Specialization:    spec,
				AvgConsultMinutes: avg,
				IsActive:          true,
			}
			if err := tx.Create(&doc).Error; err != nil {
				return err
			}
			if body.BranchID != nil {
				_ = tx.Exec(`INSERT INTO doctor_branches (org_doctor_id, branch_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, doc.ID, *body.BranchID).Error
			}
		} else if body.Role == models.RolePatient {
			_ = tx.Create(&models.OrgPatient{
				OrganizationID: orgID,
				UserID:         &user.ID,
				Name:           user.Name,
				Email:          user.Email,
				Phone:          user.Phone,
				Status:         "active",
			}).Error
		}

		services.RecordAudit(tx, &orgID, actorID, "member.added", "membership", membership.ID, map[string]any{
			"user_id": user.ID,
			"role":    body.Role,
		})
		return nil
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to add member"})
	}

	_ = database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Preload("User").Preload("Branch").First(&membership, membership.ID).Error
	})
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"member": membership})
}

func (h *OrgHandler) UpdateMember(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	actorID := c.Locals("user_id").(uint)
	actorRole := c.Locals("org_role").(models.OrgRole)
	memberID := c.Params("memberId")

	var body struct {
		Role     *models.OrgRole `json:"role"`
		Status   *string         `json:"status"`
		BranchID *uint           `json:"branch_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	var membership models.OrganizationMembership
	err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND organization_id = ?", memberID, orgID).First(&membership).Error; err != nil {
			return fiber.NewError(fiber.StatusNotFound, "Member not found")
		}
		if body.Role != nil {
			if *body.Role == models.RoleSuperAdmin || (*body.Role == models.RoleOrgOwner && actorRole != models.RoleOrgOwner) {
				return fiber.NewError(fiber.StatusForbidden, "Cannot assign requested role")
			}
			membership.Role = *body.Role
		}
		if body.Status != nil && (*body.Status == "active" || *body.Status == "inactive") {
			membership.Status = *body.Status
		}
		if body.BranchID != nil {
			membership.BranchID = body.BranchID
		}
		if err := tx.Save(&membership).Error; err != nil {
			return err
		}
		services.RecordAudit(tx, &orgID, actorID, "member.updated", "membership", membership.ID, map[string]any{
			"role":   membership.Role,
			"status": membership.Status,
		})
		return nil
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to update member"})
	}
	return c.JSON(fiber.Map{"member": membership})
}

func (h *OrgHandler) ListAuditLogs(c *fiber.Ctx) error {
	orgID := c.Locals("org_id").(uint)
	var logs []models.AuditLog
	if err := database.WithTenantTx(h.DB, orgID, func(tx *gorm.DB) error {
		return tx.Where("organization_id = ?", orgID).Order("id DESC").Limit(200).Find(&logs).Error
	}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch audit logs"})
	}
	return c.JSON(fiber.Map{"audit_logs": logs})
}
