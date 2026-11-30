package handlers

import (
	"fmt"
	"regexp"
	"strings"

	"project/internal/database"
	"project/internal/models"
	"project/internal/services"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type PlatformHandler struct {
	DB *gorm.DB
}

var nonSlugChars = regexp.MustCompile(`[^a-z0-9-]+`)

func slugify(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.ReplaceAll(s, " ", "-")
	s = nonSlugChars.ReplaceAllString(s, "")
	return strings.Trim(s, "-")
}

// RegisterOrganization creates a new Organization, Main Branch, and Owner user (or links current user).
func (h *PlatformHandler) RegisterOrganization(c *fiber.Ctx) error {
	var body struct {
		OrganizationName string `json:"organization_name"`
		Slug             string `json:"slug"`
		Timezone         string `json:"timezone"`
		BranchName       string `json:"branch_name"`
		BranchAddress    string `json:"branch_address"`
		OwnerName        string `json:"owner_name"`
		OwnerEmail       string `json:"owner_email"`
		OwnerPassword    string `json:"owner_password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	body.OrganizationName = strings.TrimSpace(body.OrganizationName)
	body.OwnerName = strings.TrimSpace(body.OwnerName)
	body.OwnerEmail = strings.TrimSpace(strings.ToLower(body.OwnerEmail))
	if body.OrganizationName == "" || body.OwnerName == "" || body.OwnerEmail == "" || len(body.OwnerPassword) < 6 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "organization_name, owner_name, owner_email, and owner_password (min 6 chars) are required",
		})
	}

	slug := slugify(body.Slug)
	if slug == "" {
		slug = slugify(body.OrganizationName)
	}
	if slug == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid organization slug"})
	}

	var existingOrg models.Organization
	if err := h.DB.Where("slug = ?", slug).First(&existingOrg).Error; err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "Organization slug already in use"})
	}

	var existingUser models.User
	if err := h.DB.Where("email = ?", body.OwnerEmail).First(&existingUser).Error; err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "Owner email is already registered"})
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(body.OwnerPassword), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to hash password"})
	}

	tz := strings.TrimSpace(body.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	branchName := strings.TrimSpace(body.BranchName)
	if branchName == "" {
		branchName = "Main Branch"
	}

	var org models.Organization
	var branch models.Branch
	var owner models.User

	err = h.DB.Transaction(func(tx *gorm.DB) error {
		org = models.Organization{
			Name:                    body.OrganizationName,
			Slug:                    slug,
			Status:                  models.OrgStatusActive,
			Timezone:                tz,
			BookingCutoffMinutes:    30,
			CancelCutoffMinutes:     60,
			AutoConfirmAppointments: true,
			DefaultSlotMinutes:      15,
		}
		if err := tx.Create(&org).Error; err != nil {
			return err
		}
		if err := tx.Exec("SELECT set_config('app.current_org_id', ?, true)", fmt.Sprintf("%d", org.ID)).Error; err != nil {
			return err
		}

		branch = models.Branch{
			OrganizationID: org.ID,
			Name:           branchName,
			Address:        strings.TrimSpace(body.BranchAddress),
			Timezone:       tz,
			IsActive:       true,
		}
		if err := tx.Create(&branch).Error; err != nil {
			return err
		}

		owner = models.User{
			Name:         body.OwnerName,
			Email:        body.OwnerEmail,
			PasswordHash: string(hash),
			IsSuperAdmin: false,
			Status:       "active",
		}
		if err := tx.Create(&owner).Error; err != nil {
			return err
		}

		if err := tx.Create(&models.OrganizationMembership{
			OrganizationID: org.ID,
			UserID:         owner.ID,
			Role:           models.RoleOrgOwner,
			BranchID:       &branch.ID,
			Status:         "active",
		}).Error; err != nil {
			return err
		}

		services.RecordAudit(tx, &org.ID, owner.ID, "organization.registered", "organization", org.ID, map[string]any{
			"name": org.Name,
			"slug": org.Slug,
		})
		return nil
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to register organization"})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message":      "Organization registered successfully",
		"organization": org,
		"branch":       branch,
		"owner":        owner,
	})
}

func (h *PlatformHandler) Overview(c *fiber.Ctx) error {
	var totalOrgs, activeOrgs, suspendedOrgs, totalUsers, totalAppointments int64
	h.DB.Model(&models.Organization{}).Count(&totalOrgs)
	h.DB.Model(&models.Organization{}).Where("status = ?", models.OrgStatusActive).Count(&activeOrgs)
	h.DB.Model(&models.Organization{}).Where("status = ?", models.OrgStatusSuspended).Count(&suspendedOrgs)
	h.DB.Model(&models.User{}).Count(&totalUsers)
	h.DB.Raw("SELECT carequeue_platform_appointment_count()").Scan(&totalAppointments)

	return c.JSON(fiber.Map{
		"total_organizations":     totalOrgs,
		"active_organizations":    activeOrgs,
		"suspended_organizations": suspendedOrgs,
		"total_users":             totalUsers,
		"total_appointments":      totalAppointments,
	})
}

func (h *PlatformHandler) ListOrganizations(c *fiber.Ctx) error {
	var orgs []models.Organization
	if err := h.DB.Order("id DESC").Find(&orgs).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to fetch organizations"})
	}
	for i := range orgs {
		_ = database.WithTenantTx(h.DB, orgs[i].ID, func(tx *gorm.DB) error {
			return tx.Where("organization_id = ?", orgs[i].ID).Order("id ASC").Find(&orgs[i].Branches).Error
		})
	}
	return c.JSON(fiber.Map{"organizations": orgs})
}

func (h *PlatformHandler) UpdateOrganizationStatus(c *fiber.Ctx) error {
	orgID := c.Params("orgId")
	var body struct {
		Status models.OrgStatus `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if body.Status != models.OrgStatusActive && body.Status != models.OrgStatusSuspended {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Status must be active or suspended"})
	}

	var org models.Organization
	if err := h.DB.First(&org, orgID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Organization not found"})
	}

	org.Status = body.Status
	if err := h.DB.Save(&org).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to update organization status"})
	}

	actorID := c.Locals("user_id").(uint)
	services.RecordAudit(h.DB, &org.ID, actorID, "organization.status_changed", "organization", org.ID, map[string]any{
		"status": body.Status,
	})

	return c.JSON(fiber.Map{"message": "Organization status updated", "organization": org})
}
