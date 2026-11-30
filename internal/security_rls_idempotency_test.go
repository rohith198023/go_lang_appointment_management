package internal_test

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"project/internal/config"
	"project/internal/database"
	"project/internal/models"
	"project/internal/services"
	"project/internal/worker"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestStrictPostgreSQLTenantIsolation(t *testing.T) {
	app, db := setupTestApp(t)
	ts := time.Now().UnixNano()

	// 1. Register Org A and Org B
	emailA := fmt.Sprintf("rls-a-%d@test.local", ts)
	code, resA := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
		"organization_name": "RLS Clinic A",
		"slug":              fmt.Sprintf("rls-a-%d", ts),
		"timezone":          "UTC",
		"branch_name":       "Branch A",
		"owner_name":        "Owner A",
		"owner_email":       emailA,
		"owner_password":    "password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("register Org A: %d %v", code, resA)
	}
	orgAID := uint(resA["organization"].(map[string]any)["id"].(float64))
	branchAID := uint(resA["branch"].(map[string]any)["id"].(float64))

	emailB := fmt.Sprintf("rls-b-%d@test.local", ts)
	code, resB := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
		"organization_name": "RLS Clinic B",
		"slug":              fmt.Sprintf("rls-b-%d", ts),
		"timezone":          "UTC",
		"branch_name":       "Branch B",
		"owner_name":        "Owner B",
		"owner_email":       emailB,
		"owner_password":    "password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("register Org B: %d %v", code, resB)
	}
	orgBID := uint(resB["organization"].(map[string]any)["id"].(float64))

	// Login both owners
	_, loginA := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{"email": emailA, "password": "password123"})
	tokA := loginA["token"].(string)
	_, loginB := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{"email": emailB, "password": "password123"})
	tokB := loginB["token"].(string)

	// Create patient in Org A and Org B
	code, patARes := doReq(t, app, http.MethodPost, "/api/v1/org/patients", tokA, orgAID, map[string]any{
		"name": "Patient Alpha", "email": fmt.Sprintf("pata-%d@test.local", ts),
	})
	if code != http.StatusCreated {
		t.Fatalf("create patient A: %d %v", code, patARes)
	}
	patAID := uint(patARes["patient"].(map[string]any)["id"].(float64))

	code, patBRes := doReq(t, app, http.MethodPost, "/api/v1/org/patients", tokB, orgBID, map[string]any{
		"name": "Patient Beta", "email": fmt.Sprintf("patb-%d@test.local", ts),
	})
	if code != http.StatusCreated {
		t.Fatalf("create patient B: %d %v", code, patBRes)
	}
	patBID := uint(patBRes["patient"].(map[string]any)["id"].(float64))

	// --- A. Missing tenant context fails closed ---
	t.Run("MissingTenantContext", func(t *testing.T) {
		tenantTables := []string{
			"branches", "departments", "organization_memberships",
			"org_doctors", "doctor_branches", "org_patients", "doctor_schedules",
			"schedule_breaks", "schedule_exceptions", "appointments",
			"appointment_histories", "queue_entries", "notifications", "outbox_events",
		}
		for _, tbl := range tenantTables {
			var cnt int64
			if err := db.Table(tbl).Count(&cnt).Error; err != nil {
				t.Fatalf("count %s without context: %v", tbl, err)
			}
			if cnt != 0 {
				t.Fatalf("RLS LEAK: table %s returned %d rows without app.current_org_id!", tbl, cnt)
			}
		}

		// INSERT without tenant context must fail with RLS policy error
		err := db.Create(&models.Branch{OrganizationID: orgAID, Name: "Sneaky Branch", Timezone: "UTC", IsActive: true}).Error
		if err == nil {
			t.Fatalf("expected INSERT into branches without tenant context to fail RLS WITH CHECK")
		}

		// UPDATE & DELETE without tenant context must affect 0 rows
		upd := db.Model(&models.OrgPatient{}).Where("id = ?", patAID).Update("name", "Hacked")
		if upd.RowsAffected != 0 {
			t.Fatalf("expected 0 rows updated without tenant context, got %d", upd.RowsAffected)
		}
		del := db.Where("id = ?", patAID).Delete(&models.OrgPatient{})
		if del.RowsAffected != 0 {
			t.Fatalf("expected 0 rows deleted without tenant context, got %d", del.RowsAffected)
		}

		// WithTenantTx(db, 0, ...) must fail closed
		if err := database.WithTenantTx(db, 0, func(tx *gorm.DB) error { return nil }); err == nil {
			t.Fatalf("expected WithTenantTx with orgID=0 to fail closed")
		}
	})

	// --- B. Invalid tenant context fails closed ---
	t.Run("InvalidTenantContext", func(t *testing.T) {
		// Non-numeric app.current_org_id must fail PostgreSQL cast
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec("SELECT set_config('app.current_org_id', 'not-a-bigint', true)").Error; err != nil {
				return err
			}
			var cnt int64
			return tx.Table("org_patients").Count(&cnt).Error
		})
		if err == nil {
			t.Fatalf("expected invalid non-numeric app.current_org_id to fail closed")
		}

		// Zero / negative app.current_org_id must return 0 rows
		for _, bad := range []string{"0", "-1", ""} {
			var cnt int64
			err := db.Transaction(func(tx *gorm.DB) error {
				if err := tx.Exec("SELECT set_config('app.current_org_id', ?, true)", bad).Error; err != nil {
					return err
				}
				return tx.Table("org_patients").Count(&cnt).Error
			})
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", bad, err)
			}
			if cnt != 0 {
				t.Fatalf("expected 0 rows for app.current_org_id=%q, got %d", bad, cnt)
			}
		}

		// Invalid HTTP X-Organization-ID headers must return 400
		for _, badHdr := range []string{"abc", "0", "-5"} {
			req, _ := http.NewRequest(http.MethodGet, "/api/v1/org/branches", nil)
			req.Header.Set("Authorization", "Bearer "+tokA)
			req.Header.Set("X-Organization-ID", badHdr)
			resp, err := app.Test(req, -1)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected 400 for X-Organization-ID=%q, got %d", badHdr, resp.StatusCode)
			}
		}
	})

	// --- C. Organization A accessing Organization B (SQL & HTTP) ---
	t.Run("CrossTenantAccessBlocked", func(t *testing.T) {
		err := database.WithTenantTx(db, orgAID, func(tx *gorm.DB) error {
			// Direct SELECT for Org B patient
			var cnt int64
			if err := tx.Model(&models.OrgPatient{}).Where("id = ?", patBID).Count(&cnt).Error; err != nil {
				return err
			}
			if cnt != 0 {
				t.Fatalf("RLS LEAK: Org A saw Org B patient %d", patBID)
			}

			// Unfiltered aggregate / subquery across org_patients
			var allIDs []uint
			if err := tx.Model(&models.OrgPatient{}).Pluck("organization_id", &allIDs).Error; err != nil {
				return err
			}
			for _, oid := range allIDs {
				if oid != orgAID {
					t.Fatalf("RLS LEAK: Org A query returned row from org %d", oid)
				}
			}

			// Cross-tenant UPDATE attempt
			upd := tx.Model(&models.OrgPatient{}).Where("id = ?", patBID).Update("name", "Tampered")
			if upd.RowsAffected != 0 {
				t.Fatalf("RLS LEAK: Org A updated %d rows in Org B", upd.RowsAffected)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("WithTenantTx Org A: %v", err)
		}

		// Cross-tenant INSERT attempt while scoped to Org A (separate tx because SQLSTATE 42501 aborts the tx)
		insertErr := database.WithTenantTx(db, orgAID, func(tx *gorm.DB) error {
			return tx.Create(&models.Branch{OrganizationID: orgBID, Name: "CrossOrg", Timezone: "UTC", IsActive: true}).Error
		})
		if insertErr == nil {
			t.Fatalf("RLS LEAK: Org A was able to INSERT branch for Org B")
		}

		// HTTP cross-tenant attempt
		c, _ := doReq(t, app, http.MethodGet, fmt.Sprintf("/api/v1/org/patients/%d", patBID), tokA, orgBID, nil)
		if c != http.StatusForbidden {
			t.Fatalf("expected 403 for Org A accessing Org B via HTTP, got %d", c)
		}
	})

	// --- D. Connection pool reuse between two organizations (MaxOpenConns=1) ---
	t.Run("ConnectionPoolReuseIsolation", func(t *testing.T) {
		poolDB, err := gorm.Open(postgres.New(postgres.Config{
			DSN:                  os.Getenv("DSN"),
			PreferSimpleProtocol: true,
		}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		if err != nil {
			t.Fatalf("open single-conn pool: %v", err)
		}
		sqlDB, err := poolDB.DB()
		if err != nil {
			t.Fatalf("poolDB.DB(): %v", err)
		}
		defer sqlDB.Close()
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)

		// 1. Run transaction for Org A on the single connection
		if err := database.WithTenantTx(poolDB, orgAID, func(tx *gorm.DB) error {
			var p models.OrgPatient
			return tx.Where("id = ?", patAID).First(&p).Error
		}); err != nil {
			t.Fatalf("Org A on pool1: %v", err)
		}

		// 2. Immediately run an unscoped query on the EXACT SAME connection -> must see 0 rows
		var leaked int64
		if err := poolDB.Model(&models.OrgPatient{}).Count(&leaked).Error; err != nil {
			t.Fatalf("unscoped count on reused conn: %v", err)
		}
		if leaked != 0 {
			t.Fatalf("POOL LEAK: reused connection retained tenant context and saw %d rows!", leaked)
		}

		// 3. Immediately run transaction for Org B on the EXACT SAME connection -> must see only Org B
		if err := database.WithTenantTx(poolDB, orgBID, func(tx *gorm.DB) error {
			var cntA int64
			tx.Model(&models.OrgPatient{}).Where("organization_id = ?", orgAID).Count(&cntA)
			if cntA != 0 {
				t.Fatalf("POOL LEAK: Org B tx saw %d rows from Org A", cntA)
			}
			var cntB int64
			tx.Model(&models.OrgPatient{}).Where("id = ?", patBID).Count(&cntB)
			if cntB != 1 {
				t.Fatalf("expected 1 Org B patient on reused conn, got %d", cntB)
			}
			return nil
		}); err != nil {
			t.Fatalf("Org B on pool1: %v", err)
		}
	})

	// --- E. Concurrent requests belonging to different organizations ---
	t.Run("ConcurrentMultiOrgIsolation", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make(chan error, 10)
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				orgID := orgAID
				otherOrgID := orgBID
				if idx%2 == 1 {
					orgID = orgBID
					otherOrgID = orgAID
				}
				err := database.WithTenantTx(db, orgID, func(tx *gorm.DB) error {
					var pats []models.OrgPatient
					if err := tx.Find(&pats).Error; err != nil {
						return err
					}
					for _, p := range pats {
						if p.OrganizationID == otherOrgID {
							return fmt.Errorf("goroutine %d (org %d) saw patient from org %d", idx, orgID, otherOrgID)
						}
					}
					return nil
				})
				if err != nil {
					errs <- err
				}
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
	})

	// --- F. Background outbox worker & dead-letter / recovery ---
	t.Run("OutboxWorkerAndRecovery", func(t *testing.T) {
		// Direct query on outbox_events without tenant context must return 0 rows
		var directCnt int64
		db.Model(&models.OutboxEvent{}).Count(&directCnt)
		if directCnt != 0 {
			t.Fatalf("RLS LEAK: outbox_events returned %d rows without tenant context", directCnt)
		}

		// Seed one pending event for Org A and one stale 'processing' event (simulating crashed worker) for Org B
		var evAID, evBID uint
		_ = database.WithTenantTx(db, orgAID, func(tx *gorm.DB) error {
			ev := models.OutboxEvent{
				OrganizationID: orgAID,
				UserID:         1,
				EventType:      "test.pending",
				RecipientEmail: fmt.Sprintf("outbox-a-%d@test.local", ts),
				Title:          "Pending",
				Message:        "Hello A",
				Status:         "pending",
				MaxAttempts:    3,
				NextRetryAt:    time.Now().Add(-1 * time.Second),
			}
			if err := tx.Create(&ev).Error; err != nil {
				return err
			}
			evAID = ev.ID
			return nil
		})
		_ = database.WithTenantTx(db, orgBID, func(tx *gorm.DB) error {
			ev := models.OutboxEvent{
				OrganizationID: orgBID,
				UserID:         1,
				EventType:      "test.recovered",
				RecipientEmail: fmt.Sprintf("outbox-b-%d@test.local", ts),
				Title:          "Recovered",
				Message:        "Hello B",
				Status:         "processing",
				MaxAttempts:    3,
				NextRetryAt:    time.Now().Add(-1 * time.Minute),
			}
			if err := tx.Create(&ev).Error; err != nil {
				return err
			}
			evBID = ev.ID
			return nil
		})

		cfg := config.Load()
		cfg.SMTPHost = "" // In-app skip mode -> succeeds cleanly
		processed := worker.ProcessOutboxOnce(db, cfg)
		if processed < 2 {
			t.Fatalf("expected at least 2 outbox events processed (including recovered), got %d", processed)
		}

		var evA, evB models.OutboxEvent
		_ = database.WithTenantTx(db, orgAID, func(tx *gorm.DB) error {
			return tx.First(&evA, evAID).Error
		})
		_ = database.WithTenantTx(db, orgBID, func(tx *gorm.DB) error {
			return tx.First(&evB, evBID).Error
		})
		if evA.Status != "delivered" || evB.Status != "delivered" {
			t.Fatalf("expected both events delivered, got A=%s B=%s", evA.Status, evB.Status)
		}

		// Dead-letter test: SMTP configured to unreachable port + Attempts = MaxAttempts - 1
		var dlID uint
		_ = database.WithTenantTx(db, orgAID, func(tx *gorm.DB) error {
			ev := models.OutboxEvent{
				OrganizationID: orgAID,
				UserID:         1,
				EventType:      "test.deadletter",
				RecipientEmail: "dl@test.local",
				Title:          "Dead Letter",
				Message:        "Fail me",
				Status:         "pending",
				Attempts:       2,
				MaxAttempts:    3,
				NextRetryAt:    time.Now().Add(-1 * time.Second),
			}
			if err := tx.Create(&ev).Error; err != nil {
				return err
			}
			dlID = ev.ID
			return nil
		})
		badCfg := cfg
		badCfg.SMTPHost = "127.0.0.1"
		badCfg.SMTPPort = 19999
		badCfg.SMTPUser = "u"
		badCfg.SMTPPass = "p"
		_ = worker.ProcessOutboxOnce(db, badCfg)

		var dlEv models.OutboxEvent
		_ = database.WithTenantTx(db, orgAID, func(tx *gorm.DB) error {
			return tx.First(&dlEv, dlID).Error
		})
		if dlEv.Status != "dead_letter" || dlEv.Attempts != 3 || dlEv.LastError == "" {
			t.Fatalf("expected dead_letter after max attempts, got status=%s attempts=%d err=%q", dlEv.Status, dlEv.Attempts, dlEv.LastError)
		}
		_ = branchAID
	})
}

func TestIdempotencyAndConcurrencyHardening(t *testing.T) {
	app, db := setupTestApp(t)
	ts := time.Now().UnixNano()

	ownerEmail := fmt.Sprintf("idem-owner-%d@test.local", ts)
	code, regRes := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
		"organization_name": "Idem Clinic",
		"slug":              fmt.Sprintf("idem-clinic-%d", ts),
		"timezone":          "UTC",
		"branch_name":       "Main",
		"owner_name":        "Owner",
		"owner_email":       ownerEmail,
		"owner_password":    "password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("register: %d %v", code, regRes)
	}
	orgID := uint(regRes["organization"].(map[string]any)["id"].(float64))
	branchID := uint(regRes["branch"].(map[string]any)["id"].(float64))

	_, loginRes := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{"email": ownerEmail, "password": "password123"})
	tok := loginRes["token"].(string)

	// Add Doctor
	docEmail := fmt.Sprintf("idem-doc-%d@test.local", ts)
	code, _ = doReq(t, app, http.MethodPost, "/api/v1/org/members", tok, orgID, map[string]any{
		"name": "Dr Idem", "email": docEmail, "password": "password123",
		"role": "doctor", "branch_id": branchID, "specialization": "General", "avg_consult_minutes": 15,
	})
	if code != http.StatusCreated {
		t.Fatalf("add doctor: %d", code)
	}
	_, docList := doReq(t, app, http.MethodGet, "/api/v1/org/doctors", tok, orgID, nil)
	doctorID := uint(docList["doctors"].([]any)[0].(map[string]any)["id"].(float64))

	// Create 7-day schedule 08:00-18:00
	targetDay := time.Now().UTC().AddDate(0, 0, 2)
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", doctorID), tok, orgID, map[string]any{
		"branch_id": branchID, "day_of_week": int(targetDay.Weekday()),
		"start_time": "08:00", "end_time": "18:00", "slot_duration_minutes": 15,
	})
	if code != http.StatusCreated {
		t.Fatalf("create schedule: %d", code)
	}

	// Create 2 Patients
	_, p1Res := doReq(t, app, http.MethodPost, "/api/v1/org/patients", tok, orgID, map[string]any{"name": "Pat 1", "email": fmt.Sprintf("p1-%d@test.local", ts)})
	pat1ID := uint(p1Res["patient"].(map[string]any)["id"].(float64))
	_, p2Res := doReq(t, app, http.MethodPost, "/api/v1/org/patients", tok, orgID, map[string]any{"name": "Pat 2", "email": fmt.Sprintf("p2-%d@test.local", ts)})
	pat2ID := uint(p2Res["patient"].(map[string]any)["id"].(float64))

	// Fetch available slots
	dateStr := targetDay.Format("2006-01-02")
	_, slotsRes := doReq(t, app, http.MethodGet, fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", orgID, doctorID, branchID, dateStr), "", 0, nil)
	slots := slotsRes["slots"].([]any)
	slot1 := slots[0].(map[string]any)["start_at"].(string)
	slot2 := slots[1].(map[string]any)["start_at"].(string)

	var org models.Organization
	if err := db.First(&org, orgID).Error; err != nil {
		t.Fatalf("load org: %v", err)
	}
	t1, _ := time.Parse(time.RFC3339, slot1)
	t2, _ := time.Parse(time.RFC3339, slot2)

	// 1. Idempotency-key replay & different-payload rejection
	idemKey := fmt.Sprintf("idem-%d", ts)
	a1, err := services.BookAppointment(db, org, 1, models.RoleOrgOwner, services.BookAppointmentInput{
		BranchID: branchID, DoctorID: doctorID, PatientID: pat1ID, StartAt: t1, Notes: "Checkup", IdempotencyKey: idemKey,
	})
	if err != nil {
		t.Fatalf("first idempotent book: %v", err)
	}
	a1Replay, err := services.BookAppointment(db, org, 1, models.RoleOrgOwner, services.BookAppointmentInput{
		BranchID: branchID, DoctorID: doctorID, PatientID: pat1ID, StartAt: t1, Notes: "Checkup", IdempotencyKey: idemKey,
	})
	if err != nil || a1Replay.ID != a1.ID {
		t.Fatalf("idempotent replay failed: err=%v id1=%d id2=%d", err, a1.ID, a1Replay.ID)
	}

	// Same key with DIFFERENT payload (different slot or different patient) must fail with ErrIdempotencyConflict
	_, err = services.BookAppointment(db, org, 1, models.RoleOrgOwner, services.BookAppointmentInput{
		BranchID: branchID, DoctorID: doctorID, PatientID: pat2ID, StartAt: t2, Notes: "Different", IdempotencyKey: idemKey,
	})
	if err == nil || !strings.Contains(err.Error(), "idempotency") {
		t.Fatalf("expected ErrIdempotencyConflict for mismatched payload, got: %v", err)
	}

	// 2. Concurrent identical idempotency-key race
	raceKey := fmt.Sprintf("race-%d", ts)
	var wg sync.WaitGroup
	raceIDs := make([]uint, 2)
	raceErrs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ap, e := services.BookAppointment(db, org, 1, models.RoleOrgOwner, services.BookAppointmentInput{
				BranchID: branchID, DoctorID: doctorID, PatientID: pat2ID, StartAt: t2, Notes: "Race", IdempotencyKey: raceKey,
			})
			raceErrs[idx] = e
			if ap != nil {
				raceIDs[idx] = ap.ID
			}
		}(i)
	}
	wg.Wait()
	if raceErrs[0] != nil || raceErrs[1] != nil || raceIDs[0] == 0 || raceIDs[0] != raceIDs[1] {
		t.Fatalf("concurrent idempotency race failed: errs=%v ids=%v", raceErrs, raceIDs)
	}

	// 3. Transaction rollback on failed reschedule (reschedule a1 onto t2 which is booked by pat2)
	_, err = services.RescheduleAppointment(db, org, a1.ID, t2, 1, models.RoleOrgOwner)
	if err == nil {
		t.Fatalf("expected reschedule onto occupied slot to fail")
	}
	var a1After models.Appointment
	_ = database.WithTenantTx(db, orgID, func(tx *gorm.DB) error {
		return tx.First(&a1After, a1.ID).Error
	})
	if a1After.Status != models.ApptConfirmed {
		t.Fatalf("expected original appointment to remain confirmed after rollback, got %s", a1After.Status)
	}

	// 4. Simultaneous check-in on same appointment -> only 1 succeeds
	ciErrs := make([]error, 2)
	var checkedInEntry *models.QueueEntry
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			en, err := services.CheckInAppointment(db, org, a1.ID, 1)
			ciErrs[idx] = err
			if err == nil && en != nil {
				checkedInEntry = en
			}
		}(i)
	}
	wg.Wait()
	ciOK := 0
	for _, e := range ciErrs {
		if e == nil {
			ciOK++
		}
	}
	if ciOK != 1 || checkedInEntry == nil {
		t.Fatalf("expected exactly 1 concurrent check-in to succeed, got %d (%v)", ciOK, ciErrs)
	}

	// 5. CompleteConsultation before StartConsultation must fail state-machine check
	if _, err := services.CompleteConsultation(db, org, checkedInEntry.ID, 1); err == nil {
		t.Fatalf("expected CompleteConsultation to reject appointment still in waiting status")
	}

	// 6. Simultaneous StartConsultation on same queue entry -> only 1 succeeds
	scErrs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, scErrs[idx] = services.StartConsultation(db, org, checkedInEntry.ID, 1)
		}(i)
	}
	wg.Wait()
	scOK := 0
	for _, e := range scErrs {
		if e == nil {
			scOK++
		}
	}
	if scOK != 1 {
		t.Fatalf("expected exactly 1 concurrent StartConsultation to succeed, got %d (%v)", scOK, scErrs)
	}

	// 7. CompleteConsultation succeeds once in_consultation, and subsequent UpdateQueueStatus(no_show) is rejected
	if _, err := services.CompleteConsultation(db, org, checkedInEntry.ID, 1); err != nil {
		t.Fatalf("expected CompleteConsultation to succeed: %v", err)
	}
	if _, err := services.UpdateQueueStatus(db, org, checkedInEntry.ID, models.QueueNoShow, 1); err == nil {
		t.Fatalf("expected UpdateQueueStatus(no_show) on completed queue entry to fail")
	}
}
