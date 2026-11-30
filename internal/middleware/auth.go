package middleware

import (
	"strconv"
	"strings"
	"time"

	"project/internal/auth"
	"project/internal/config"
	"project/internal/database"
	"project/internal/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

func RequireAuth(db *gorm.DB, cfg config.Config) fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := c.Get("Authorization")
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" || strings.TrimSpace(parts[1]) == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Missing or invalid Authorization header"})
		}

		claims, err := auth.ParseToken(cfg.JWTSecret, parts[1])
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Invalid or expired token"})
		}

		var session models.UserSession
		if err := db.Where("token_jti = ? AND revoked_at IS NULL AND expires_at > ?", claims.JTI, time.Now()).
			First(&session).Error; err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Session expired or revoked"})
		}

		var user models.User
		if err := db.Where("id = ? AND status = ?", claims.UserID, "active").First(&user).Error; err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Account inactive or not found"})
		}

		c.Locals("user_id", user.ID)
		c.Locals("user", user)
		c.Locals("session_jti", claims.JTI)
		c.Locals("is_super_admin", user.IsSuperAdmin)
		if session.ActiveOrgID != nil {
			c.Locals("active_org_id", *session.ActiveOrgID)
		}
		return c.Next()
	}
}

func RequireSuperAdmin() fiber.Handler {
	return func(c *fiber.Ctx) error {
		isSuper, _ := c.Locals("is_super_admin").(bool)
		if !isSuper {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Platform Super Admin access required"})
		}
		return c.Next()
	}
}

// RequireTenantRole resolves the active organization from X-Organization-ID or session active_org_id,
// verifies an active membership in an active organization, and enforces RBAC roles.
func RequireTenantRole(db *gorm.DB, allowedRoles ...models.OrgRole) fiber.Handler {
	roleSet := make(map[models.OrgRole]bool, len(allowedRoles))
	for _, r := range allowedRoles {
		roleSet[r] = true
	}

	return func(c *fiber.Ctx) error {
		userID, ok := c.Locals("user_id").(uint)
		if !ok || userID == 0 {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
		}

		var orgID uint
		if raw := strings.TrimSpace(c.Get("X-Organization-ID")); raw != "" {
			parsed, err := strconv.ParseUint(raw, 10, 64)
			if err != nil || parsed == 0 {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid X-Organization-ID header"})
			}
			orgID = uint(parsed)
		} else if sessOrg, ok := c.Locals("active_org_id").(uint); ok && sessOrg > 0 {
			orgID = sessOrg
		}

		if orgID == 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Organization context is required"})
		}

		var org models.Organization
		if err := db.First(&org, orgID).Error; err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Organization not found"})
		}
		if org.Status != models.OrgStatusActive {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Organization is suspended"})
		}

		var membership models.OrganizationMembership
		if err := database.WithTenantTx(db, orgID, func(tx *gorm.DB) error {
			return tx.Where("organization_id = ? AND user_id = ? AND status = ?", orgID, userID, "active").
				First(&membership).Error
		}); err != nil {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "You do not have an active membership in this organization"})
		}

		if len(roleSet) > 0 && !roleSet[membership.Role] {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Insufficient role permissions"})
		}

		c.Locals("org_id", org.ID)
		c.Locals("organization", org)
		c.Locals("org_role", membership.Role)
		c.Locals("membership", membership)
		return c.Next()
	}
}
