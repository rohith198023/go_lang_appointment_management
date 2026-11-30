package handlers

import (
	"fmt"
	"strings"
	"time"

	"project/internal/auth"
	"project/internal/config"
	"project/internal/database"
	"project/internal/models"
	"project/internal/services"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthHandler struct {
	DB  *gorm.DB
	Cfg config.Config
}

func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var body struct {
		Name            string `json:"name"`
		Email           string `json:"email"`
		Phone           string `json:"phone"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
		OrganizationID  *uint  `json:"organization_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	body.Name = strings.TrimSpace(body.Name)
	body.Email = strings.TrimSpace(strings.ToLower(body.Email))
	body.Phone = strings.TrimSpace(body.Phone)
	if body.Name == "" || body.Email == "" || len(body.Password) < 6 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Name, valid email, and password (min 6 chars) are required"})
	}
	if body.ConfirmPassword != "" && body.Password != body.ConfirmPassword {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Passwords do not match"})
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to secure password"})
	}

	var created models.User
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		var existing models.User
		if err := tx.Where("email = ?", body.Email).First(&existing).Error; err == nil {
			// Generic message: do not reveal whether the email belongs to an existing account
			return fiber.NewError(fiber.StatusBadRequest, "Unable to complete registration. If you already have an account, please sign in.")
		}

		created = models.User{
			Name:         body.Name,
			Email:        body.Email,
			Phone:        body.Phone,
			PasswordHash: string(hash),
			IsSuperAdmin: false,
			Status:       "active",
		}
		if err := tx.Create(&created).Error; err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(err.Error(), "23505") {
				return fiber.NewError(fiber.StatusBadRequest, "Unable to complete registration. If you already have an account, please sign in.")
			}
			return err
		}

		if body.OrganizationID != nil && *body.OrganizationID > 0 {
			var org models.Organization
			if err := tx.Where("id = ? AND status = ?", *body.OrganizationID, models.OrgStatusActive).First(&org).Error; err != nil {
				return fiber.NewError(fiber.StatusBadRequest, "Selected organization not found or inactive")
			}
			if err := tx.Exec("SELECT set_config('app.current_org_id', ?, true)", fmt.Sprintf("%d", org.ID)).Error; err != nil {
				return err
			}
			if err := tx.Create(&models.OrganizationMembership{
				OrganizationID: org.ID,
				UserID:         created.ID,
				Role:           models.RolePatient,
				Status:         "active",
			}).Error; err != nil {
				return err
			}
			if err := tx.Create(&models.OrgPatient{
				OrganizationID: org.ID,
				UserID:         &created.ID,
				Name:           created.Name,
				Email:          created.Email,
				Phone:          created.Phone,
				Status:         "active",
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Registration failed"})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Account created successfully",
		"user":    created,
	})
}

func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	email := strings.TrimSpace(strings.ToLower(body.Email))
	if email == "" || body.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Email and password are required"})
	}

	var user models.User
	if err := h.DB.Where("email = ? AND status = ?", email, "active").
		First(&user).Error; err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Invalid email or password"})
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(body.Password)); err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Invalid email or password"})
	}

	user.Memberships, _ = loadUserMemberships(h.DB, user.ID)
	return h.issueSessionResponse(c, user, nil)
}

func (h *AuthHandler) RequestOTP(c *fiber.Ctx) error {
	var body struct {
		Email string `json:"email"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	email := strings.TrimSpace(strings.ToLower(body.Email))
	var user models.User
	if err := h.DB.Where("email = ? AND status = ?", email, "active").First(&user).Error; err != nil {
		return c.JSON(fiber.Map{"message": "If an account exists, a verification code has been sent"})
	}

	// Enforce 60-second resend cooldown
	var recent models.OTPChallenge
	if err := h.DB.Where("user_id = ? AND consumed_at IS NULL AND created_at > ?", user.ID, time.Now().Add(-60*time.Second)).
		Order("id DESC").First(&recent).Error; err == nil {
		return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": "Please wait 60 seconds before requesting another OTP"})
	}

	code, err := auth.GenerateNumericOTP()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to generate OTP"})
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to store OTP"})
	}

	_ = h.DB.Create(&models.OTPChallenge{
		UserID:    user.ID,
		Purpose:   "login",
		CodeHash:  string(hash),
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}).Error

	if err := auth.SendOTPEmail(h.Cfg, user.Email, code); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to send OTP email"})
	}

	return c.JSON(fiber.Map{"message": "Verification code sent"})
}

func (h *AuthHandler) VerifyOTP(c *fiber.Ctx) error {
	var body struct {
		Email string `json:"email"`
		OTP   string `json:"otp"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	email := strings.TrimSpace(strings.ToLower(body.Email))
	otp := strings.TrimSpace(body.OTP)
	if email == "" || otp == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Email and OTP are required"})
	}

	var user models.User
	if err := h.DB.Where("email = ? AND status = ?", email, "active").First(&user).Error; err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Invalid verification code"})
	}

	var challenge models.OTPChallenge
	if err := h.DB.Where("user_id = ? AND consumed_at IS NULL AND expires_at > ?", user.ID, time.Now()).
		Order("id DESC").First(&challenge).Error; err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Invalid or expired OTP"})
	}

	if challenge.Attempts >= 5 {
		now := time.Now()
		_ = h.DB.Model(&challenge).Update("consumed_at", &now).Error
		return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": "Maximum OTP attempts exceeded. Request a new code."})
	}

	if err := bcrypt.CompareHashAndPassword([]byte(challenge.CodeHash), []byte(otp)); err != nil {
		nextAttempts := challenge.Attempts + 1
		updates := map[string]any{"attempts": nextAttempts}
		if nextAttempts >= 5 {
			now := time.Now()
			updates["consumed_at"] = &now
		}
		_ = h.DB.Model(&challenge).Updates(updates).Error
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Invalid or expired OTP"})
	}

	now := time.Now()
	_ = h.DB.Model(&challenge).Update("consumed_at", &now).Error

	user.Memberships, _ = loadUserMemberships(h.DB, user.ID)
	return h.issueSessionResponse(c, user, nil)
}

func loadUserMemberships(db *gorm.DB, userID uint) ([]models.OrganizationMembership, error) {
	var memberships []models.OrganizationMembership
	if err := database.WithUserTx(db, userID, func(tx *gorm.DB) error {
		return tx.Preload("Organization").
			Where("user_id = ? AND status = ?", userID, "active").
			Find(&memberships).Error
	}); err != nil {
		return nil, err
	}

	orgBranches := make(map[uint][]models.Branch)
	for i := range memberships {
		orgID := memberships[i].OrganizationID
		branches, seen := orgBranches[orgID]
		if !seen {
			_ = database.WithTenantTx(db, orgID, func(tx *gorm.DB) error {
				return tx.Where("organization_id = ?", orgID).Order("id ASC").Find(&branches).Error
			})
			orgBranches[orgID] = branches
		}
		memberships[i].Organization.Branches = branches
		if memberships[i].BranchID != nil {
			for j := range branches {
				if branches[j].ID == *memberships[i].BranchID {
					b := branches[j]
					memberships[i].Branch = &b
					break
				}
			}
		}
	}
	return memberships, nil
}

func filterActiveMemberships(memberships []models.OrganizationMembership) []models.OrganizationMembership {
	active := make([]models.OrganizationMembership, 0, len(memberships))
	for _, m := range memberships {
		if m.Status == "active" && m.Organization.Status == models.OrgStatusActive {
			active = append(active, m)
		}
	}
	return active
}

func (h *AuthHandler) issueSessionResponse(c *fiber.Ctx, user models.User, preferredOrgID *uint) error {
	activeMemberships := filterActiveMemberships(user.Memberships)

	var activeOrgID *uint
	if preferredOrgID != nil {
		activeOrgID = preferredOrgID
	} else if len(activeMemberships) == 1 {
		// Case A: User belongs to exactly 1 active organization -> auto-select it
		id := activeMemberships[0].OrganizationID
		activeOrgID = &id
	}
	// Case B (>1 orgs) & Case C (0 orgs): activeOrgID remains nil until user selects/joins

	tokenStr, jti, expiresAt, err := auth.GenerateToken(h.Cfg.JWTSecret, user.ID, activeOrgID, user.IsSuperAdmin, 24*time.Hour)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to generate token"})
	}

	if err := h.DB.Create(&models.UserSession{
		UserID:      user.ID,
		ActiveOrgID: activeOrgID,
		TokenJTI:    jti,
		ExpiresAt:   expiresAt,
	}).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create session"})
	}

	return c.JSON(fiber.Map{
		"message":       "Login successful",
		"token":         tokenStr,
		"user":          user,
		"active_org_id": activeOrgID,
		"memberships":   activeMemberships,
	})
}

func (h *AuthHandler) Me(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	var user models.User
	if err := h.DB.First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "User not found"})
	}
	user.Memberships, _ = loadUserMemberships(h.DB, userID)

	activeMemberships := filterActiveMemberships(user.Memberships)

	var activeOrgID *uint
	if v, ok := c.Locals("active_org_id").(uint); ok && v > 0 {
		for _, m := range activeMemberships {
			if m.OrganizationID == v {
				activeOrgID = &v
				break
			}
		}
	}

	return c.JSON(fiber.Map{
		"user":          user,
		"active_org_id": activeOrgID,
		"memberships":   activeMemberships,
	})
}

func (h *AuthHandler) ListMyOrganizations(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	memberships, err := loadUserMemberships(h.DB, userID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to load organizations"})
	}
	activeMemberships := filterActiveMemberships(memberships)
	var activeOrgID *uint
	if v, ok := c.Locals("active_org_id").(uint); ok && v > 0 {
		activeOrgID = &v
	}
	return c.JSON(fiber.Map{
		"organizations": activeMemberships,
		"active_org_id": activeOrgID,
	})
}

func (h *AuthHandler) SwitchOrganization(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	jti := c.Locals("session_jti").(string)

	var body struct {
		OrganizationID uint `json:"organization_id"`
	}
	if err := c.BodyParser(&body); err != nil || body.OrganizationID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "organization_id is required"})
	}

	var membership models.OrganizationMembership
	if err := database.WithTenantTx(h.DB, body.OrganizationID, func(tx *gorm.DB) error {
		return tx.Preload("Organization").
			Where("organization_id = ? AND user_id = ? AND status = ?", body.OrganizationID, userID, "active").
			First(&membership).Error
	}); err != nil {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "No active membership in requested organization"})
	}
	if membership.Organization.Status != models.OrgStatusActive {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Organization is suspended"})
	}

	now := time.Now()
	res := h.DB.Model(&models.UserSession{}).
		Where("token_jti = ? AND revoked_at IS NULL", jti).
		Updates(map[string]any{"active_org_id": body.OrganizationID, "revoked_at": &now})
	if res.Error != nil || res.RowsAffected == 0 {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Session already rotated or revoked"})
	}

	var user models.User
	_ = h.DB.First(&user, userID).Error
	user.Memberships, _ = loadUserMemberships(h.DB, userID)

	orgID := body.OrganizationID
	return h.issueSessionResponse(c, user, &orgID)
}

func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	jti, _ := c.Locals("session_jti").(string)
	if jti != "" {
		now := time.Now()
		_ = h.DB.Model(&models.UserSession{}).Where("token_jti = ?", jti).Update("revoked_at", &now).Error
	}
	return c.JSON(fiber.Map{"message": "Signed out"})
}

func (h *AuthHandler) UpdateProfile(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	var body struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	updates := map[string]any{}
	if strings.TrimSpace(body.Name) != "" {
		updates["name"] = strings.TrimSpace(body.Name)
	}
	if strings.TrimSpace(body.Phone) != "" {
		updates["phone"] = strings.TrimSpace(body.Phone)
	}
	if len(updates) > 0 {
		_ = h.DB.Model(&models.User{}).Where("id = ?", userID).Updates(updates).Error
		services.RecordAudit(h.DB, nil, userID, "user.profile_updated", "user", userID, nil)
	}

	var user models.User
	_ = h.DB.First(&user, userID).Error
	return c.JSON(fiber.Map{"message": "Profile updated", "user": user})
}

func (h *AuthHandler) ChangePassword(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if len(body.NewPassword) < 8 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "New password must be at least 8 characters"})
	}

	var user models.User
	if err := h.DB.First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "User not found"})
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(body.CurrentPassword)); err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Current password is incorrect"})
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(body.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to secure password"})
	}

	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.User{}).Where("id = ?", userID).Update("password_hash", string(hash)).Error; err != nil {
			return err
		}
		now := time.Now()
		// Revoke all active sessions on credential change
		if err := tx.Model(&models.UserSession{}).
			Where("user_id = ? AND revoked_at IS NULL", userID).
			Update("revoked_at", &now).Error; err != nil {
			return err
		}
		services.RecordAudit(tx, nil, userID, "user.password_changed", "user", userID, nil)
		return nil
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to change password"})
	}

	return c.JSON(fiber.Map{"message": "Password changed. Please sign in again."})
}
