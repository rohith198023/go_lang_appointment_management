package database

import (
	"fmt"
	"strings"
	"time"

	"project/internal/config"
	"project/internal/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openGorm(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  dsn,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, err
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(25)
		sqlDB.SetMaxIdleConns(10)
		sqlDB.SetConnMaxLifetime(5 * time.Minute)
	}
	return db, nil
}

func Connect(cfg config.Config) (*gorm.DB, error) {
	if cfg.DSN == "" {
		return nil, fmt.Errorf("database DSN is not configured")
	}

	migrateDSN := cfg.MigrateDSN
	if migrateDSN == "" {
		migrateDSN = cfg.DSN
	}

	migDB, err := openGorm(migrateDSN)
	if err != nil {
		return nil, fmt.Errorf("unable to connect to migration database: %w", err)
	}
	if err := Migrate(migDB); err != nil {
		return nil, err
	}
	if migrateDSN != cfg.DSN {
		if sqlDB, err := migDB.DB(); err == nil {
			_ = sqlDB.Close()
		}
		appDB, err := openGorm(cfg.DSN)
		if err != nil {
			return nil, fmt.Errorf("unable to connect to app database: %w", err)
		}
		return appDB, nil
	}
	return migDB, nil
}

func Migrate(db *gorm.DB) error {
	if err := db.Exec(`CREATE EXTENSION IF NOT EXISTS btree_gist;`).Error; err != nil {
		return fmt.Errorf("enable btree_gist: %w", err)
	}

	// Preserve legacy tables if they exist without organization_id
	preserveLegacyTable(db, "appointments", "appointments_legacy")
	preserveLegacyTable(db, "notifications", "notifications_legacy")

	err := db.AutoMigrate(
		&models.User{},
		&models.UserSession{},
		&models.OTPChallenge{},
		&models.Organization{},
		&models.Branch{},
		&models.Department{},
		&models.OrganizationMembership{},
		&models.OrgDoctor{},
		&models.OrgPatient{},
		&models.DoctorSchedule{},
		&models.ScheduleBreak{},
		&models.ScheduleException{},
		&models.Appointment{},
		&models.AppointmentHistory{},
		&models.QueueEntry{},
		&models.Notification{},
		&models.AuditLog{},
		&models.OutboxEvent{},
		&models.SchemaMigration{},
	)
	if err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}

	// Composite performance indexes
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_appt_org_doctor_start ON appointments (organization_id, doctor_id, start_at);`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_queue_org_branch_doc_date ON queue_entries (organization_id, branch_id, doctor_id, queue_date, position);`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_outbox_status_retry ON outbox_events (status, next_retry_at);`)

	// Double-booking exclusion constraint at PostgreSQL level
	db.Exec(`
		DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1 FROM pg_constraint WHERE conname = 'no_overlapping_doctor_appointments'
			) THEN
				ALTER TABLE appointments
				ADD CONSTRAINT no_overlapping_doctor_appointments
				EXCLUDE USING gist (
					doctor_id WITH =,
					tstzrange(start_at, end_at) WITH &&
				)
				WHERE (deleted_at IS NULL AND status NOT IN ('cancelled', 'rescheduled', 'no_show'));
			END IF;
		END $$;
	`)

	// Unique daily queue token per org, branch, doctor, and date
	db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_queue_daily_token ON queue_entries (organization_id, branch_id, doctor_id, queue_date, token_number);`)
	// Unique org_patient per (organization_id, user_id) for enrolled portal users
	db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_org_patient_user ON org_patients (organization_id, user_id) WHERE user_id IS NOT NULL AND deleted_at IS NULL;`)

	// Apply strict fail-closed PostgreSQL Row-Level Security (RLS) policies on tenant-scoped tables
	strictTenantTables := []string{
		"branches",
		"departments",
		"org_doctors",
		"org_patients",
		"doctor_schedules",
		"schedule_breaks",
		"schedule_exceptions",
		"appointments",
		"appointment_histories",
		"queue_entries",
		"notifications",
		"outbox_events",
	}
	for _, tbl := range strictTenantTables {
		policySQL := fmt.Sprintf(`
			ALTER TABLE %s ENABLE ROW LEVEL SECURITY;
			ALTER TABLE %s FORCE ROW LEVEL SECURITY;
			DROP POLICY IF EXISTS tenant_isolation_%s ON %s;
			CREATE POLICY tenant_isolation_%s ON %s
			USING (
				NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
				AND organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
			)
			WITH CHECK (
				NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
				AND organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
			);
		`, tbl, tbl, tbl, tbl, tbl, tbl)
		if err := db.Exec(policySQL).Error; err != nil {
			return fmt.Errorf("RLS setup for %s: %w", tbl, err)
		}
	}

	// organization_memberships: SELECT allows either active org context OR current user context (own memberships only);
	// INSERT/UPDATE/DELETE strictly require active org context.
	membershipPolicySQL := `
		ALTER TABLE organization_memberships ENABLE ROW LEVEL SECURITY;
		ALTER TABLE organization_memberships FORCE ROW LEVEL SECURITY;
		DROP POLICY IF EXISTS tenant_isolation_organization_memberships ON organization_memberships;
		DROP POLICY IF EXISTS tenant_isolation_org_memberships_select ON organization_memberships;
		DROP POLICY IF EXISTS tenant_isolation_org_memberships_insert ON organization_memberships;
		DROP POLICY IF EXISTS tenant_isolation_org_memberships_update ON organization_memberships;
		DROP POLICY IF EXISTS tenant_isolation_org_memberships_delete ON organization_memberships;
		CREATE POLICY tenant_isolation_org_memberships_select ON organization_memberships
		FOR SELECT USING (
			(
				NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
				AND organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
			)
			OR (
				NULLIF(current_setting('app.current_user_id', true), '')::bigint > 0
				AND user_id = NULLIF(current_setting('app.current_user_id', true), '')::bigint
			)
		);
		CREATE POLICY tenant_isolation_org_memberships_insert ON organization_memberships
		FOR INSERT WITH CHECK (
			NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
			AND organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
		);
		CREATE POLICY tenant_isolation_org_memberships_update ON organization_memberships
		FOR UPDATE USING (
			NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
			AND organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
		) WITH CHECK (
			NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
			AND organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
		);
		CREATE POLICY tenant_isolation_org_memberships_delete ON organization_memberships
		FOR DELETE USING (
			NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
			AND organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
		);
	`
	if err := db.Exec(membershipPolicySQL).Error; err != nil {
		return fmt.Errorf("RLS setup for organization_memberships: %w", err)
	}

	// doctor_branches join table: fail-closed RLS scoped via owning org_doctors row
	doctorBranchesPolicySQL := `
		DO $$
		BEGIN
			IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'doctor_branches') THEN
				ALTER TABLE doctor_branches ENABLE ROW LEVEL SECURITY;
				ALTER TABLE doctor_branches FORCE ROW LEVEL SECURITY;
				DROP POLICY IF EXISTS tenant_isolation_doctor_branches ON doctor_branches;
				CREATE POLICY tenant_isolation_doctor_branches ON doctor_branches
				USING (
					EXISTS (
						SELECT 1 FROM org_doctors d
						WHERE d.id = doctor_branches.org_doctor_id
						  AND NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
						  AND d.organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
					)
				)
				WITH CHECK (
					EXISTS (
						SELECT 1 FROM org_doctors d
						WHERE d.id = doctor_branches.org_doctor_id
						  AND NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
						  AND d.organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
					)
					AND EXISTS (
						SELECT 1 FROM branches b
						WHERE b.id = doctor_branches.branch_id
						  AND NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
						  AND b.organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
					)
				);
			END IF;
		END $$;
	`
	if err := db.Exec(doctorBranchesPolicySQL).Error; err != nil {
		return fmt.Errorf("RLS setup for doctor_branches: %w", err)
	}

	// Narrowly scoped SECURITY DEFINER functions for background outbox claiming and platform aggregate count
	outboxClaimFnSQL := `
		CREATE OR REPLACE FUNCTION carequeue_claim_outbox_events(batch_limit integer DEFAULT 25)
		RETURNS SETOF outbox_events
		LANGUAGE plpgsql
		SECURITY DEFINER
		SET search_path = public, pg_temp
		AS $$
		DECLARE
			safe_limit integer := LEAST(GREATEST(COALESCE(batch_limit, 25), 1), 100);
		BEGIN
			RETURN QUERY
			WITH claimed AS (
				SELECT id
				FROM outbox_events
				WHERE (status = 'pending' AND next_retry_at <= NOW())
				   OR (status = 'processing' AND next_retry_at <= NOW())
				ORDER BY id ASC
				LIMIT safe_limit
				FOR UPDATE SKIP LOCKED
			)
			UPDATE outbox_events o
			SET status = 'processing',
			    next_retry_at = NOW() + interval '5 minutes'
			FROM claimed c
			WHERE o.id = c.id
			RETURNING o.*;
		END;
		$$;
	`
	if err := db.Exec(outboxClaimFnSQL).Error; err != nil {
		return fmt.Errorf("create carequeue_claim_outbox_events: %w", err)
	}

	platformCountFnSQL := `
		CREATE OR REPLACE FUNCTION carequeue_platform_appointment_count()
		RETURNS bigint
		LANGUAGE sql
		SECURITY DEFINER
		SET search_path = public, pg_temp
		AS $$
			SELECT COUNT(*)::bigint FROM appointments WHERE deleted_at IS NULL;
		$$;
	`
	if err := db.Exec(platformCountFnSQL).Error; err != nil {
		return fmt.Errorf("create carequeue_platform_appointment_count: %w", err)
	}

	// Ensure non-superuser app role has DML access and execute permissions on scoped functions
	_ = db.Exec(`DO $$ BEGIN
		IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'carequeue_app') THEN
			GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO carequeue_app;
			GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO carequeue_app;
			REVOKE ALL ON FUNCTION carequeue_claim_outbox_events(integer) FROM PUBLIC;
			GRANT EXECUTE ON FUNCTION carequeue_claim_outbox_events(integer) TO carequeue_app;
			REVOKE ALL ON FUNCTION carequeue_platform_appointment_count() FROM PUBLIC;
			GRANT EXECUTE ON FUNCTION carequeue_platform_appointment_count() TO carequeue_app;
		END IF;
	END $$;`).Error

	// Record versioned migration milestones idempotently
	migrations := []models.SchemaMigration{
		{Version: "001_multi_tenant_core", Description: "Multi-tenant organizations, branches, departments, RBAC memberships, schedules"},
		{Version: "002_rls_and_exclusion_constraints", Description: "PostgreSQL FORCE ROW LEVEL SECURITY, GIST overlap exclusion, daily token uniqueness"},
		{Version: "003_outbox_and_idempotency", Description: "Transactional outbox_events, appointment idempotency_key, OTP attempt tracking"},
	}
	for _, m := range migrations {
		var existing models.SchemaMigration
		if err := db.Where("version = ?", m.Version).First(&existing).Error; err == gorm.ErrRecordNotFound {
			m.AppliedAt = time.Now()
			_ = db.Create(&m).Error
		}
	}

	return seedAndBackfill(db)
}

func preserveLegacyTable(db *gorm.DB, table, legacyName string) {
	var exists bool
	db.Raw(`SELECT EXISTS (
		SELECT 1 FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name = ?
	)`, table).Scan(&exists)
	if !exists {
		return
	}
	var hasOrgCol bool
	db.Raw(`SELECT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = ? AND column_name = 'organization_id'
	)`, table).Scan(&hasOrgCol)
	if !hasOrgCol {
		_ = db.Exec(fmt.Sprintf(`ALTER TABLE %s RENAME TO %s;`, table, legacyName)).Error
	}
}

// WithTenantTx executes fn inside a PostgreSQL transaction with transaction-local app.current_org_id set for RLS.
// Fails closed if orgID == 0.
func WithTenantTx(db *gorm.DB, orgID uint, fn func(tx *gorm.DB) error) error {
	if orgID == 0 {
		return fmt.Errorf("tenant context org_id is required")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.current_org_id', ?, true)", fmt.Sprintf("%d", orgID)).Error; err != nil {
			return err
		}
		return fn(tx)
	})
}

// WithUserTx executes fn inside a PostgreSQL transaction with transaction-local app.current_user_id set
// for user-scoped membership lookups. Fails closed if userID == 0.
func WithUserTx(db *gorm.DB, userID uint, fn func(tx *gorm.DB) error) error {
	if userID == 0 {
		return fmt.Errorf("user context user_id is required")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.current_user_id', ?, true)", fmt.Sprintf("%d", userID)).Error; err != nil {
			return err
		}
		return fn(tx)
	})
}

func seedAndBackfill(db *gorm.DB) error {
	// Skip default seeding if any organization already exists
	var orgCount int64
	if err := db.Model(&models.Organization{}).Count(&orgCount).Error; err == nil && orgCount > 0 {
		return nil
	}

	// 1. Ensure Test Clinic & Main Branch exist
	var defaultOrg models.Organization
	if err := db.Where("slug = ?", "test-clinic").First(&defaultOrg).Error; err == gorm.ErrRecordNotFound {
		defaultOrg = models.Organization{
			Name:                    "Test Clinic",
			Slug:                    "test-clinic",
			Status:                  models.OrgStatusActive,
			Timezone:                "UTC",
			BookingCutoffMinutes:    30,
			CancelCutoffMinutes:     60,
			AutoConfirmAppointments: true,
			DefaultSlotMinutes:      15,
		}
		if err := db.Create(&defaultOrg).Error; err != nil {
			return err
		}
	}

	var mainBranch models.Branch
	if err := db.Where("organization_id = ? AND name = ?", defaultOrg.ID, "Main Branch").First(&mainBranch).Error; err == gorm.ErrRecordNotFound {
		mainBranch = models.Branch{
			OrganizationID: defaultOrg.ID,
			Name:           "Main Branch",
			Address:        "Test Medical Center",
			Timezone:       "UTC",
			IsActive:       true,
		}
		if err := db.Create(&mainBranch).Error; err != nil {
			return err
		}
	}

	// 2. Ensure Test User (Super Admin + Org Owner) exists
	testEmail := "test@carequeue.test"
	var testUser models.User
	if err := db.Where("email = ?", testEmail).First(&testUser).Error; err == gorm.ErrRecordNotFound {
		hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		testUser = models.User{
			Name:         "Test User",
			Email:        testEmail,
			PasswordHash: string(hash),
			IsSuperAdmin: true,
			Status:       "active",
		}
		if err := db.Create(&testUser).Error; err != nil {
			return err
		}
	}

	// Give test user an org_owner membership in Test Clinic if missing
	var membership models.OrganizationMembership
	if err := db.Where("organization_id = ? AND user_id = ?", defaultOrg.ID, testUser.ID).First(&membership).Error; err == gorm.ErrRecordNotFound {
		_ = db.Create(&models.OrganizationMembership{
			OrganizationID: defaultOrg.ID,
			UserID:         testUser.ID,
			Role:           models.RoleOrgOwner,
			BranchID:       &mainBranch.ID,
			Status:         "active",
		}).Error
	}

	// 3. Idempotently migrate legacy doctors & patients if legacy tables exist
	migrateLegacyDoctors(db, defaultOrg.ID, mainBranch.ID)
	migrateLegacyPatients(db, defaultOrg.ID)

	return nil
}

func migrateLegacyDoctors(db *gorm.DB, orgID, branchID uint) {
	var exists bool
	db.Raw(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema='public' AND table_name='doctors')`).Scan(&exists)
	if !exists {
		return
	}
	type legacyDoc struct {
		ID             uint
		Name           string
		Email          string
		Password       string
		Specialization string
		AvgconsultMin  int
	}
	var rows []legacyDoc
	db.Raw(`SELECT id, name, email, password, specialization, avgconsult_min FROM doctors WHERE deleted_at IS NULL`).Scan(&rows)
	for _, r := range rows {
		email := strings.TrimSpace(strings.ToLower(r.Email))
		if email == "" {
			continue
		}
		var u models.User
		if err := db.Where("email = ?", email).First(&u).Error; err == gorm.ErrRecordNotFound {
			pw := r.Password
			if !strings.HasPrefix(pw, "$2a$") && !strings.HasPrefix(pw, "$2b$") {
				if h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost); err == nil {
					pw = string(h)
				}
			}
			u = models.User{Name: r.Name, Email: email, PasswordHash: pw, Status: "active"}
			if err := db.Create(&u).Error; err != nil {
				continue
			}
		}
		var m models.OrganizationMembership
		if err := db.Where("organization_id = ? AND user_id = ?", orgID, u.ID).First(&m).Error; err == gorm.ErrRecordNotFound {
			_ = db.Create(&models.OrganizationMembership{
				OrganizationID: orgID,
				UserID:         u.ID,
				Role:           models.RoleDoctor,
				BranchID:       &branchID,
				Status:         "active",
			}).Error
		}
		var doc models.OrgDoctor
		if err := db.Where("organization_id = ? AND user_id = ?", orgID, u.ID).First(&doc).Error; err == gorm.ErrRecordNotFound {
			avg := r.AvgconsultMin
			if avg <= 0 {
				avg = 15
			}
			_ = db.Create(&models.OrgDoctor{
				OrganizationID:    orgID,
				UserID:            u.ID,
				Specialization:    r.Specialization,
				AvgConsultMinutes: avg,
				IsActive:          true,
			}).Error
		}
	}
}

func migrateLegacyPatients(db *gorm.DB, orgID uint) {
	var exists bool
	db.Raw(`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema='public' AND table_name='patients')`).Scan(&exists)
	if !exists {
		return
	}
	type legacyPat struct {
		ID       uint
		Name     string
		Email    string
		Phone    string
		Password string
	}
	var rows []legacyPat
	db.Raw(`SELECT id, name, email, phone, password FROM patients WHERE deleted_at IS NULL`).Scan(&rows)
	for _, r := range rows {
		email := strings.TrimSpace(strings.ToLower(r.Email))
		if email == "" {
			continue
		}
		var u models.User
		if err := db.Where("email = ?", email).First(&u).Error; err == gorm.ErrRecordNotFound {
			pw := r.Password
			if !strings.HasPrefix(pw, "$2a$") && !strings.HasPrefix(pw, "$2b$") {
				if h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost); err == nil {
					pw = string(h)
				}
			}
			u = models.User{Name: r.Name, Email: email, Phone: r.Phone, PasswordHash: pw, Status: "active"}
			if err := db.Create(&u).Error; err != nil {
				continue
			}
		}
		var m models.OrganizationMembership
		if err := db.Where("organization_id = ? AND user_id = ?", orgID, u.ID).First(&m).Error; err == gorm.ErrRecordNotFound {
			_ = db.Create(&models.OrganizationMembership{
				OrganizationID: orgID,
				UserID:         u.ID,
				Role:           models.RolePatient,
				Status:         "active",
			}).Error
		}
		var pat models.OrgPatient
		if err := db.Where("organization_id = ? AND user_id = ?", orgID, u.ID).First(&pat).Error; err == gorm.ErrRecordNotFound {
			_ = db.Create(&models.OrgPatient{
				OrganizationID: orgID,
				UserID:         &u.ID,
				Name:           r.Name,
				Email:          email,
				Phone:          r.Phone,
				Status:         "active",
			}).Error
		}
	}
}
