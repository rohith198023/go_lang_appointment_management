package routes

import (
	"os"
	"strings"
	"time"

	"project/internal/config"
	"project/internal/handlers"
	"project/internal/middleware"
	"project/internal/models"
	"project/internal/observability"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/requestid"
	"gorm.io/gorm"
)

func newRateLimiter(max int, window time.Duration, keyPrefix string) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        max,
		Expiration: window,
		KeyGenerator: func(c *fiber.Ctx) string {
			return keyPrefix + ":" + c.IP()
		},
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Too many requests. Please wait before retrying.",
			})
		},
	})
}

func Setup(app *fiber.App, db *gorm.DB, cfg config.Config) {
	app.Use(requestid.New())
	app.Use(observability.RequestLogger())

	rawOrigins := strings.TrimSpace(os.Getenv("CORS_ORIGINS"))
	var cleanOrigins []string
	for _, part := range strings.Split(rawOrigins, ",") {
		o := strings.TrimRight(strings.TrimSpace(part), "/")
		if o == "" {
			continue
		}
		if o != "*" && !strings.HasPrefix(o, "http://") && !strings.HasPrefix(o, "https://") {
			o = "https://" + o
		}
		cleanOrigins = append(cleanOrigins, o)
	}
	allowedOrigins := strings.Join(cleanOrigins, ",")
	if allowedOrigins == "" {
		allowedOrigins = "http://localhost:5173,http://127.0.0.1:5173"
	}
	app.Use(cors.New(cors.Config{
		AllowOrigins: allowedOrigins,
		AllowHeaders: "Origin, Content-Type, Accept, Authorization, X-Organization-ID, Idempotency-Key",
		AllowMethods: "GET, POST, PUT, PATCH, DELETE, OPTIONS",
	}))

	// Health & Observability Endpoints
	app.Get("/health/live", observability.LivenessHandler)
	app.Get("/health/ready", observability.ReadinessHandler(db))
	app.Get("/metrics", observability.MetricsHandler(db))

	authH := &handlers.AuthHandler{DB: db, Cfg: cfg}
	platH := &handlers.PlatformHandler{DB: db}
	orgH := &handlers.OrgHandler{DB: db}
	clinH := &handlers.ClinicalHandler{DB: db}

	v1 := app.Group("/api/v1")

	loginLimiter := newRateLimiter(20, 1*time.Minute, "login")
	otpReqLimiter := newRateLimiter(10, 1*time.Minute, "otp_req")
	otpVerifyLimiter := newRateLimiter(15, 1*time.Minute, "otp_ver")
	orgRegLimiter := newRateLimiter(10, 1*time.Minute, "org_reg")

	// Public Auth & Organization Registration
	v1.Post("/auth/register", loginLimiter, authH.Register)
	v1.Post("/auth/login", loginLimiter, authH.Login)
	v1.Post("/auth/otp/request", otpReqLimiter, authH.RequestOTP)
	v1.Post("/auth/otp/verify", otpVerifyLimiter, authH.VerifyOTP)
	v1.Post("/organizations/register", orgRegLimiter, platH.RegisterOrganization)

	// Public Discovery
	v1.Get("/public/organizations", clinH.ListPublicOrganizations)
	v1.Get("/public/organizations/:orgId/doctors", clinH.ListPublicOrgDoctors)
	v1.Get("/public/organizations/:orgId/doctors/:doctorId/slots", clinH.GetDoctorAvailableSlots)

	// Authenticated Global User Routes
	authed := v1.Group("", middleware.RequireAuth(db, cfg))
	authed.Get("/auth/me", authH.Me)
	authed.Get("/auth/organizations", authH.ListMyOrganizations)
	authed.Post("/auth/select-organization", authH.SwitchOrganization)
	authed.Post("/auth/switch-organization", authH.SwitchOrganization)
	authed.Post("/auth/logout", authH.Logout)
	authed.Put("/auth/profile", authH.UpdateProfile)
	authed.Post("/auth/change-password", authH.ChangePassword)
	authed.Post("/org/join-patient", clinH.JoinOrganizationAsPatient)

	// Platform Super Admin Routes
	platform := authed.Group("/platform", middleware.RequireSuperAdmin())
	platform.Get("/overview", platH.Overview)
	platform.Get("/organizations", platH.ListOrganizations)
	platform.Patch("/organizations/:orgId/status", platH.UpdateOrganizationStatus)

	// Role middlewares for /api/v1/org/*
	requireAdmin := middleware.RequireTenantRole(db, models.RoleOrgOwner, models.RoleOrgAdmin)
	requireAnyMember := middleware.RequireTenantRole(db,
		models.RoleOrgOwner, models.RoleOrgAdmin, models.RoleReceptionist, models.RoleDoctor, models.RolePatient,
	)
	requireSchedEditor := middleware.RequireTenantRole(db, models.RoleOrgOwner, models.RoleOrgAdmin, models.RoleDoctor)
	requireClinicalStaff := middleware.RequireTenantRole(db, models.RoleOrgOwner, models.RoleOrgAdmin, models.RoleReceptionist, models.RoleDoctor)
	requireFrontDesk := middleware.RequireTenantRole(db, models.RoleOrgOwner, models.RoleOrgAdmin, models.RoleReceptionist)

	// Organization Settings, Branches, Departments, Members, Audit Logs (Owner / Admin)
	org := authed.Group("/org")
	org.Get("/settings", requireAdmin, orgH.GetSettings)
	org.Put("/settings", requireAdmin, orgH.UpdateSettings)
	org.Post("/branches", requireAdmin, orgH.CreateBranch)
	org.Put("/branches/:branchId", requireAdmin, orgH.UpdateBranch)
	org.Post("/departments", requireAdmin, orgH.CreateDepartment)
	org.Get("/members", requireAdmin, orgH.ListMembers)
	org.Post("/members", requireAdmin, orgH.AddMember)
	org.Patch("/members/:memberId", requireAdmin, orgH.UpdateMember)
	org.Get("/audit-logs", requireAdmin, orgH.ListAuditLogs)

	// Shared Read/Action Access for Org Members
	org.Get("/branches", requireAnyMember, orgH.ListBranches)
	org.Get("/departments", requireAnyMember, orgH.ListDepartments)
	org.Get("/doctors", requireAnyMember, clinH.ListOrgDoctors)
	org.Get("/doctors/:doctorId/schedules", requireAnyMember, clinH.ListDoctorSchedules)
	org.Get("/doctors/:doctorId/exceptions", requireAnyMember, clinH.ListScheduleExceptions)
	org.Get("/appointments", requireAnyMember, clinH.ListAppointments)
	org.Post("/appointments", requireAnyMember, clinH.BookAppointment)
	org.Post("/appointments/:appointmentId/transition", requireAnyMember, clinH.TransitionAppointment)
	org.Post("/appointments/:appointmentId/reschedule", requireAnyMember, clinH.RescheduleAppointment)
	org.Get("/appointments/:appointmentId/history", requireAnyMember, clinH.GetAppointmentHistory)
	org.Get("/queues", requireAnyMember, clinH.ListQueues)
	org.Get("/notifications", requireAnyMember, clinH.ListNotifications)
	org.Patch("/notifications/:notificationId/read", requireAnyMember, clinH.MarkNotificationRead)

	// Doctor & Admin Schedule Management
	org.Post("/doctors/:doctorId/schedules", requireSchedEditor, clinH.CreateDoctorSchedule)
	org.Put("/schedules/:scheduleId", requireSchedEditor, clinH.UpdateDoctorSchedule)
	org.Delete("/schedules/:scheduleId", requireSchedEditor, clinH.DeleteDoctorSchedule)
	org.Post("/doctors/:doctorId/exceptions", requireSchedEditor, clinH.CreateScheduleException)

	// Patient Directory & Receptionist Check-in
	org.Get("/patients", requireClinicalStaff, clinH.ListOrgPatients)
	org.Get("/patients/:patientId", requireClinicalStaff, clinH.GetOrgPatient)
	org.Post("/patients", requireFrontDesk, clinH.CreateOrgPatient)
	org.Post("/appointments/:appointmentId/check-in", requireFrontDesk, clinH.CheckIn)

	// Queue Operations (Receptionist, Doctor, Admin, Owner)
	org.Post("/queues/call-next", requireClinicalStaff, clinH.CallNext)
	org.Post("/queues/:queueId/start", requireClinicalStaff, clinH.StartConsultation)
	org.Post("/queues/:queueId/complete", requireClinicalStaff, clinH.CompleteConsultation)
	org.Post("/queues/:queueId/skip", requireClinicalStaff, clinH.UpdateQueueEntryStatus(models.QueueSkipped))
	org.Post("/queues/:queueId/no-show", requireClinicalStaff, clinH.UpdateQueueEntryStatus(models.QueueNoShow))
}
