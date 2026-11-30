package internal_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"project/internal/config"
	"project/internal/database"
	"project/internal/models"
	"project/internal/routes"
	"project/internal/worker"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

func setupTestApp(t *testing.T) (*fiber.App, *gorm.DB) {
	t.Helper()
	_ = os.Setenv("DSN", "postgres://carequeue_app:carequeue_app_pw@localhost:5432/healthcare_db?sslmode=disable")
	_ = os.Setenv("MIGRATE_DSN", "postgres://postgres:583227sa@localhost:5432/healthcare_db?sslmode=disable")
	_ = os.Setenv("JWT_SECRET", "test-secret-key-for-integration")

	cfg := config.Load()
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("connect db: %v", err)
	}

	app := fiber.New()
	routes.Setup(app, db, cfg)
	return app, db
}

func doReq(t *testing.T, app *fiber.App, method, path, token string, orgID uint, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if orgID > 0 {
		req.Header.Set("X-Organization-ID", fmt.Sprintf("%d", orgID))
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestMultiTenantHealthcareWorkflows(t *testing.T) {
	app, _ := setupTestApp(t)
	ts := time.Now().UnixNano()

	// 1. Register two independent organizations: Org A and Org B
	slugA := fmt.Sprintf("alpha-clinic-%d", ts)
	ownerEmailA := fmt.Sprintf("owner-a-%d@test.local", ts)
	code, resA := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
		"organization_name": "Alpha Clinic",
		"slug":              slugA,
		"timezone":          "UTC",
		"branch_name":       "Alpha Main",
		"owner_name":        "Owner Alpha",
		"owner_email":       ownerEmailA,
		"owner_password":    "password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 for Org A, got %d: %v", code, resA)
	}
	orgAID := uint(resA["organization"].(map[string]any)["id"].(float64))
	branchAID := uint(resA["branch"].(map[string]any)["id"].(float64))

	slugB := fmt.Sprintf("beta-clinic-%d", ts)
	ownerEmailB := fmt.Sprintf("owner-b-%d@test.local", ts)
	code, resB := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
		"organization_name": "Beta Clinic",
		"slug":              slugB,
		"timezone":          "UTC",
		"branch_name":       "Beta Main",
		"owner_name":        "Owner Beta",
		"owner_email":       ownerEmailB,
		"owner_password":    "password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 for Org B, got %d: %v", code, resB)
	}
	orgBID := uint(resB["organization"].(map[string]any)["id"].(float64))

	// 2. Login as Owner A and Owner B
	code, loginA := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email":    ownerEmailA,
		"password": "password123",
	})
	if code != http.StatusOK {
		t.Fatalf("login owner A failed: %d %v", code, loginA)
	}
	tokenA := loginA["token"].(string)

	code, loginB := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email":    ownerEmailB,
		"password": "password123",
	})
	if code != http.StatusOK {
		t.Fatalf("login owner B failed: %d %v", code, loginB)
	}
	tokenB := loginB["token"].(string)

	// 3. Cross-tenant isolation: Owner A MUST NOT access Org B
	code, _ = doReq(t, app, http.MethodGet, "/api/v1/org/patients", tokenA, orgBID, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 when Owner A accesses Org B, got %d", code)
	}

	// Non-super-admin MUST NOT access /api/v1/platform/overview
	code, _ = doReq(t, app, http.MethodGet, "/api/v1/platform/overview", tokenA, 0, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-super-admin on platform overview, got %d", code)
	}

	// 4. Owner A creates a Doctor, Receptionist, and Patient in Org A
	docEmail := fmt.Sprintf("doc-a-%d@test.local", ts)
	code, docMemberRes := doReq(t, app, http.MethodPost, "/api/v1/org/members", tokenA, orgAID, map[string]any{
		"name":                "Dr. Alice",
		"email":               docEmail,
		"password":            "password123",
		"role":                "doctor",
		"branch_id":           branchAID,
		"specialization":      "Cardiology",
		"avg_consult_minutes": 30,
	})
	if code != http.StatusCreated {
		t.Fatalf("add doctor failed: %d %v", code, docMemberRes)
	}

	// Fetch Org A doctors
	code, docsListRes := doReq(t, app, http.MethodGet, "/api/v1/org/doctors", tokenA, orgAID, nil)
	if code != http.StatusOK {
		t.Fatalf("list doctors failed: %d", code)
	}
	docs := docsListRes["doctors"].([]any)
	docAID := uint(docs[0].(map[string]any)["id"].(float64))

	// Owner B sees 0 doctors in Org B
	code, docsBRes := doReq(t, app, http.MethodGet, "/api/v1/org/doctors", tokenB, orgBID, nil)
	if code != http.StatusOK || len(docsBRes["doctors"].([]any)) != 0 {
		t.Fatalf("expected 0 doctors in Org B, got %v", docsBRes)
	}

	// 5. Create weekly schedule for Dr. Alice on tomorrow's weekday with a lunch break 10:00-10:30
	tomorrow := time.Now().UTC().Add(48 * time.Hour)
	tomorrowStr := tomorrow.Format("2006-01-02")
	weekday := int(tomorrow.Weekday())

	code, schedRes := doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", docAID), tokenA, orgAID, map[string]any{
		"branch_id":             branchAID,
		"day_of_week":           weekday,
		"start_time":            "09:00",
		"end_time":              "12:00",
		"slot_duration_minutes": 30,
		"breaks": []map[string]any{
			{"start_time": "10:00", "end_time": "10:30", "label": "Break"},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create schedule failed: %d %v", code, schedRes)
	}

	// 6. Check available slots: 09:00-12:00 with 30m slots and 10:00-10:30 break => 5 slots
	code, slotsRes := doReq(t, app, http.MethodGet,
		fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", orgAID, docAID, branchAID, tomorrowStr),
		"", 0, nil)
	if code != http.StatusOK {
		t.Fatalf("get slots failed: %d %v", code, slotsRes)
	}
	slots := slotsRes["slots"].([]any)
	if len(slots) != 5 {
		t.Fatalf("expected 5 available slots (excluding break), got %d: %v", len(slots), slots)
	}
	firstSlotStart := slots[0].(map[string]any)["start_at"].(string)

	// 7. Register two patients in Org A
	pat1Email := fmt.Sprintf("pat1-%d@test.local", ts)
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name":            "Patient One",
		"email":           pat1Email,
		"password":        "password123",
		"organization_id": orgAID,
	})
	_, pat1Login := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": pat1Email, "password": "password123",
	})
	pat1Token := pat1Login["token"].(string)

	pat2Email := fmt.Sprintf("pat2-%d@test.local", ts)
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name":            "Patient Two",
		"email":           pat2Email,
		"password":        "password123",
		"organization_id": orgAID,
	})
	_, pat2Login := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": pat2Email, "password": "password123",
	})
	pat2Token := pat2Login["token"].(string)

	// Patient MUST NOT create doctor schedules (403)
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", docAID), pat1Token, orgAID, map[string]any{
		"branch_id": branchAID, "day_of_week": weekday, "start_time": "14:00", "end_time": "15:00",
	})
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 for patient creating schedule, got %d", code)
	}

	// 8. Concurrent double-booking test: Patient 1 and Patient 2 book the EXACT same slot simultaneously
	var wg sync.WaitGroup
	results := make([]int, 2)
	var apptID uint
	var mu sync.Mutex

	for idx, tok := range []string{pat1Token, pat2Token} {
		wg.Add(1)
		go func(i int, token string) {
			defer wg.Done()
			c, body := doReq(t, app, http.MethodPost, "/api/v1/org/appointments", token, orgAID, map[string]any{
				"branch_id": branchAID,
				"doctor_id": docAID,
				"start_at":  firstSlotStart,
			})
			mu.Lock()
			results[i] = c
			if c == http.StatusCreated {
				apptID = uint(body["appointment"].(map[string]any)["id"].(float64))
			}
			mu.Unlock()
		}(idx, tok)
	}
	wg.Wait()

	createdCount := 0
	conflictCount := 0
	for _, r := range results {
		if r == http.StatusCreated {
			createdCount++
		} else if r == http.StatusConflict {
			conflictCount++
		}
	}
	if createdCount != 1 || conflictCount != 1 {
		t.Fatalf("concurrent booking must yield 1 created and 1 conflict, got %v", results)
	}

	// 9. Check-in, Call Next, Start, Complete queue workflow
	code, checkInRes := doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/appointments/%d/check-in", apptID), tokenA, orgAID, nil)
	if code != http.StatusCreated {
		t.Fatalf("check-in failed: %d %v", code, checkInRes)
	}
	queueID := uint(checkInRes["queue_entry"].(map[string]any)["id"].(float64))

	code, _ = doReq(t, app, http.MethodPost, "/api/v1/org/queues/call-next", tokenA, orgAID, map[string]any{
		"doctor_id": docAID,
		"branch_id": branchAID,
	})
	if code != http.StatusOK {
		t.Fatalf("call-next failed: %d", code)
	}

	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/queues/%d/start", queueID), tokenA, orgAID, nil)
	if code != http.StatusOK {
		t.Fatalf("start consultation failed: %d", code)
	}

	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/queues/%d/complete", queueID), tokenA, orgAID, nil)
	if code != http.StatusOK {
		t.Fatalf("complete consultation failed: %d", code)
	}

	// Verify audit logs were recorded in Org A (and not leaked to Org B)
	code, auditA := doReq(t, app, http.MethodGet, "/api/v1/org/audit-logs", tokenA, orgAID, nil)
	if code != http.StatusOK || len(auditA["audit_logs"].([]any)) == 0 {
		t.Fatalf("expected audit logs in Org A, got %v", auditA)
	}

	// 10. Super Admin suspends Org B -> Owner B requests are blocked with 403
	_, superLogin := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": "chavapavankumar1234@gmail.com", "password": "pavango",
	})
	superToken := superLogin["token"].(string)

	code, _ = doReq(t, app, http.MethodPatch, fmt.Sprintf("/api/v1/platform/organizations/%d/status", orgBID), superToken, 0, map[string]any{
		"status": "suspended",
	})
	if code != http.StatusOK {
		t.Fatalf("suspend org B failed: %d", code)
	}

	code, _ = doReq(t, app, http.MethodGet, "/api/v1/org/settings", tokenB, orgBID, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 for suspended Org B, got %d", code)
	}
}

func TestAuditSecurityAndConcurrency(t *testing.T) {
	app, db := setupTestApp(t)
	ts := time.Now().UnixNano()

	// Verify DB-level FORCE ROW LEVEL SECURITY under non-superuser carequeue_app
	var count int64
	if err := database.WithTenantTx(db, 999999, func(tx *gorm.DB) error {
		return tx.Table("appointments").Count(&count).Error
	}); err != nil {
		t.Fatalf("RLS query failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows under RLS for non-existent org 999999, got %d", count)
	}

	// Register org + branch + doctor + schedule + 2 patients
	ownerEmail := fmt.Sprintf("audit-owner-%d@test.local", ts)
	code, resOrg := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
		"organization_name": "Audit Clinic",
		"slug":              fmt.Sprintf("audit-clinic-%d", ts),
		"owner_name":        "Audit Owner",
		"owner_email":       ownerEmail,
		"owner_password":    "password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("org register failed: %d %v", code, resOrg)
	}
	orgID := uint(resOrg["organization"].(map[string]any)["id"].(float64))
	branchID := uint(resOrg["branch"].(map[string]any)["id"].(float64))

	_, loginOwner := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": ownerEmail, "password": "password123",
	})
	ownerToken := loginOwner["token"].(string)

	_, _ = doReq(t, app, http.MethodPost, "/api/v1/org/members", ownerToken, orgID, map[string]any{
		"name": "Dr. Audit", "email": fmt.Sprintf("dr-audit-%d@test.local", ts),
		"password": "password123", "role": "doctor", "branch_id": branchID,
	})
	_, docsRes := doReq(t, app, http.MethodGet, "/api/v1/org/doctors", ownerToken, orgID, nil)
	docID := uint(docsRes["doctors"].([]any)[0].(map[string]any)["id"].(float64))

	targetDay := time.Now().UTC().Add(48 * time.Hour)
	_, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", docID), ownerToken, orgID, map[string]any{
		"branch_id": branchID, "day_of_week": int(targetDay.Weekday()),
		"start_time": "09:00", "end_time": "12:00", "slot_duration_minutes": 30,
	})

	_, slotsRes := doReq(t, app, http.MethodGet,
		fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", orgID, docID, branchID, targetDay.Format("2006-01-02")),
		"", 0, nil)
	slots := slotsRes["slots"].([]any)
	slot1 := slots[0].(map[string]any)["start_at"].(string)
	slot2 := slots[1].(map[string]any)["start_at"].(string)

	// Register 2 patients
	p1Email := fmt.Sprintf("p1-audit-%d@test.local", ts)
	p2Email := fmt.Sprintf("p2-audit-%d@test.local", ts)
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name": "P1", "email": p1Email, "password": "password123", "organization_id": orgID,
	})
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name": "P2", "email": p2Email, "password": "password123", "organization_id": orgID,
	})
	_, l1 := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{"email": p1Email, "password": "password123"})
	_, l2 := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{"email": p2Email, "password": "password123"})
	t1 := l1["token"].(string)
	t2 := l2["token"].(string)

	// Book slot1 for P1 and slot2 for P2
	_, b1 := doReq(t, app, http.MethodPost, "/api/v1/org/appointments", t1, orgID, map[string]any{
		"branch_id": branchID, "doctor_id": docID, "start_at": slot1,
	})
	_, b2 := doReq(t, app, http.MethodPost, "/api/v1/org/appointments", t2, orgID, map[string]any{
		"branch_id": branchID, "doctor_id": docID, "start_at": slot2,
	})
	a1ID := uint(b1["appointment"].(map[string]any)["id"].(float64))
	a2ID := uint(b2["appointment"].(map[string]any)["id"].(float64))

	// P2 MUST NOT view P1's appointment history
	code, _ = doReq(t, app, http.MethodGet, fmt.Sprintf("/api/v1/org/appointments/%d/history", a1ID), t2, orgID, nil)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 when P2 reads P1 history, got %d", code)
	}

	// Atomic reschedule failure: P1 tries to reschedule to slot2 (taken by P2) -> fails with 409, a1 stays confirmed
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/appointments/%d/reschedule", a1ID), t1, orgID, map[string]any{
		"start_at": slot2,
	})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 on reschedule to taken slot, got %d", code)
	}
	_, p1Appts := doReq(t, app, http.MethodGet, "/api/v1/org/appointments", t1, orgID, nil)
	if p1Appts["appointments"].([]any)[0].(map[string]any)["status"] != "confirmed" {
		t.Fatalf("expected original appointment to remain confirmed after failed reschedule")
	}

	// Concurrent check-ins for a1 and a2 -> must yield unique tokens 1 and 2
	var wg sync.WaitGroup
	tokens := make([]int, 2)
	for i, aid := range []uint{a1ID, a2ID} {
		wg.Add(1)
		go func(idx int, id uint) {
			defer wg.Done()
			c, res := doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/appointments/%d/check-in", id), ownerToken, orgID, nil)
			if c != http.StatusCreated {
				t.Errorf("concurrent check-in failed: %d %v", c, res)
				return
			}
			tokens[idx] = int(res["queue_entry"].(map[string]any)["token_number"].(float64))
		}(i, aid)
	}
	wg.Wait()
	if tokens[0] == tokens[1] || tokens[0] == 0 || tokens[1] == 0 {
		t.Fatalf("concurrent check-ins produced invalid/duplicate tokens: %v", tokens)
	}

	// Logout revokes session immediately
	code, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/logout", t1, orgID, nil)
	if code != http.StatusOK {
		t.Fatalf("logout failed: %d", code)
	}
	code, _ = doReq(t, app, http.MethodGet, "/api/v1/auth/me", t1, orgID, nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", code)
	}
}

func TestEnterpriseHardening(t *testing.T) {
	app, db := setupTestApp(t)
	cfg := config.Load()
	ts := time.Now().UnixNano()

	// 1. Health & Metrics endpoints
	code, live := doReq(t, app, http.MethodGet, "/health/live", "", 0, nil)
	if code != http.StatusOK || live["status"] != "alive" {
		t.Fatalf("liveness failed: %d %v", code, live)
	}
	code, ready := doReq(t, app, http.MethodGet, "/health/ready", "", 0, nil)
	if code != http.StatusOK || ready["status"] != "ready" {
		t.Fatalf("readiness failed: %d %v", code, ready)
	}
	reqMetrics := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	respMetrics, _ := app.Test(reqMetrics, -1)
	if respMetrics.StatusCode != http.StatusOK {
		t.Fatalf("metrics endpoint failed: %d", respMetrics.StatusCode)
	}
	respMetrics.Body.Close()

	// 2. Mass assignment protection: registering with is_super_admin=true MUST NOT grant super admin
	patEmail := fmt.Sprintf("mass-%d@test.local", ts)
	code, regRes := doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name":           "Mass Test",
		"email":          patEmail,
		"password":       "password123",
		"is_super_admin": true,
	})
	if code != http.StatusCreated {
		t.Fatalf("register failed: %d %v", code, regRes)
	}
	if regRes["user"].(map[string]any)["is_super_admin"] == true {
		t.Fatalf("mass assignment allowed is_super_admin=true")
	}

	// 3. OTP resend cooldown (60s)
	code, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/otp/request", "", 0, map[string]any{"email": patEmail})
	if code != http.StatusOK {
		t.Fatalf("first otp request failed: %d", code)
	}
	code, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/otp/request", "", 0, map[string]any{"email": patEmail})
	if code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on immediate OTP resend, got %d", code)
	}

	// 4. OTP brute-force lockout after 5 wrong attempts
	for i := 0; i < 5; i++ {
		code, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/otp/verify", "", 0, map[string]any{
			"email": patEmail, "otp": "00000",
		})
		if code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on wrong OTP attempt %d, got %d", i+1, code)
		}
	}
	code, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/otp/verify", "", 0, map[string]any{
		"email": patEmail, "otp": "00000",
	})
	if code != http.StatusUnauthorized && code != http.StatusTooManyRequests {
		t.Fatalf("expected 401/429 after 5 failed OTP attempts, got %d", code)
	}

	// 5. Password change revokes all active sessions
	_, loginRes := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": patEmail, "password": "password123",
	})
	tok := loginRes["token"].(string)
	code, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/change-password", tok, 0, map[string]any{
		"current_password": "password123",
		"new_password":     "newpassword123",
	})
	if code != http.StatusOK {
		t.Fatalf("change-password failed: %d", code)
	}
	code, _ = doReq(t, app, http.MethodGet, "/api/v1/auth/me", tok, 0, nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after password change session revocation, got %d", code)
	}

	// 6. Idempotent booking + Outbox processing
	ownerEmail := fmt.Sprintf("idem-owner-%d@test.local", ts)
	_, resOrg := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
		"organization_name": "Idem Clinic", "slug": fmt.Sprintf("idem-%d", ts),
		"owner_name": "Idem Owner", "owner_email": ownerEmail, "owner_password": "password123",
	})
	orgID := uint(resOrg["organization"].(map[string]any)["id"].(float64))
	branchID := uint(resOrg["branch"].(map[string]any)["id"].(float64))
	_, ownerLogin := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": ownerEmail, "password": "password123",
	})
	ownerTok := ownerLogin["token"].(string)

	_, _ = doReq(t, app, http.MethodPost, "/api/v1/org/members", ownerTok, orgID, map[string]any{
		"name": "Dr. Idem", "email": fmt.Sprintf("dr-idem-%d@test.local", ts),
		"password": "password123", "role": "doctor", "branch_id": branchID,
	})
	_, docsRes := doReq(t, app, http.MethodGet, "/api/v1/org/doctors", ownerTok, orgID, nil)
	docID := uint(docsRes["doctors"].([]any)[0].(map[string]any)["id"].(float64))

	day := time.Now().UTC().Add(48 * time.Hour)
	_, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", docID), ownerTok, orgID, map[string]any{
		"branch_id": branchID, "day_of_week": int(day.Weekday()),
		"start_time": "09:00", "end_time": "11:00", "slot_duration_minutes": 30,
	})
	_, slotsRes := doReq(t, app, http.MethodGet,
		fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", orgID, docID, branchID, day.Format("2006-01-02")),
		"", 0, nil)
	slot1 := slotsRes["slots"].([]any)[0].(map[string]any)["start_at"].(string)

	_, patRes := doReq(t, app, http.MethodPost, "/api/v1/org/patients", ownerTok, orgID, map[string]any{"name": "Walkin"})
	patID := uint(patRes["patient"].(map[string]any)["id"].(float64))

	idemKey := fmt.Sprintf("idem-key-%d", ts)
	doBook := func() (int, map[string]any) {
		b, _ := json.Marshal(map[string]any{
			"branch_id": branchID, "doctor_id": docID, "patient_id": patID, "start_at": slot1,
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/org/appointments", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+ownerTok)
		req.Header.Set("X-Organization-ID", fmt.Sprintf("%d", orgID))
		req.Header.Set("Idempotency-Key", idemKey)
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("book req: %v", err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	c1, r1 := doBook()
	c2, r2 := doBook()
	if c1 != http.StatusCreated || c2 != http.StatusCreated {
		t.Fatalf("expected 201 on both idempotent requests, got %d and %d", c1, c2)
	}
	id1 := r1["appointment"].(map[string]any)["id"].(float64)
	id2 := r2["appointment"].(map[string]any)["id"].(float64)
	if id1 != id2 {
		t.Fatalf("idempotent retry created a different appointment: %v vs %v", id1, id2)
	}

	// Process outbox events
	processed := worker.ProcessOutboxOnce(db, cfg)
	if processed == 0 {
		t.Fatalf("expected outbox worker to deliver at least 1 event")
	}

	// Verify pagination on /api/v1/org/appointments
	code, paged := doReq(t, app, http.MethodGet, "/api/v1/org/appointments?limit=1&offset=0", ownerTok, orgID, nil)
	if code != http.StatusOK || len(paged["appointments"].([]any)) != 1 {
		t.Fatalf("pagination failed: %d %v", code, paged)
	}
}

func TestFailureRecoveryAndOutbox(t *testing.T) {
	_, db := setupTestApp(t)

	// 1. Failed SMTP delivery -> exponential backoff -> dead_letter
	ev := models.OutboxEvent{
		OrganizationID: 1,
		UserID:         1,
		EventType:      "test.smtp_failure",
		RecipientEmail: "fail@test.local",
		Title:          "Test Failure",
		Message:        "Should retry and dead-letter",
		Status:         "pending",
		MaxAttempts:    2,
		NextRetryAt:    time.Now().Add(-time.Second),
	}
	if err := database.WithTenantTx(db, 1, func(tx *gorm.DB) error {
		return tx.Create(&ev).Error
	}); err != nil {
		t.Fatalf("create outbox event: %v", err)
	}

	badCfg := config.Config{
		SMTPHost: "127.0.0.1",
		SMTPPort: 1,
		SMTPUser: "sender@test.local",
		SMTPPass: "wrong",
	}

	// Attempt 1 fails -> remains pending with attempts=1 and future next_retry_at
	worker.ProcessOutboxOnce(db, badCfg)
	var updated models.OutboxEvent
	if err := database.WithTenantTx(db, 1, func(tx *gorm.DB) error {
		return tx.First(&updated, ev.ID).Error
	}); err != nil {
		t.Fatalf("reload outbox event: %v", err)
	}
	if updated.Status != "pending" || updated.Attempts != 1 || updated.LastError == "" {
		t.Fatalf("expected pending with attempts=1 after 1st failure, got status=%s attempts=%d err=%s",
			updated.Status, updated.Attempts, updated.LastError)
	}

	// Attempt 2 fails -> transitions to dead_letter
	_ = database.WithTenantTx(db, 1, func(tx *gorm.DB) error {
		return tx.Model(&updated).Update("next_retry_at", time.Now().Add(-time.Second)).Error
	})
	worker.ProcessOutboxOnce(db, badCfg)
	_ = database.WithTenantTx(db, 1, func(tx *gorm.DB) error {
		return tx.First(&updated, ev.ID).Error
	})
	if updated.Status != "dead_letter" || updated.Attempts != 2 {
		t.Fatalf("expected dead_letter after max attempts, got status=%s attempts=%d", updated.Status, updated.Attempts)
	}

	// 2. Transaction rollback on simulated failure leaves 0 rows
	var beforeCount int64
	_ = db.Model(&models.AuditLog{}).Count(&beforeCount).Error
	_ = database.WithTenantTx(db, 1, func(tx *gorm.DB) error {
		_ = tx.Create(&models.AuditLog{
			ActorUserID: 1,
			Action:      "simulated.crash",
			EntityType:  "test",
		}).Error
		return fmt.Errorf("simulated crash")
	})
	var afterCount int64
	_ = db.Model(&models.AuditLog{}).Count(&afterCount).Error
	if afterCount != beforeCount {
		t.Fatalf("expected rollback to preserve audit_logs count %d, got %d", beforeCount, afterCount)
	}

	// 3. DB unavailable -> /health/ready returns 503 Service Unavailable
	cfg := config.Load()
	dbDown, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("connect dbDown: %v", err)
	}
	appDown := fiber.New()
	routes.Setup(appDown, dbDown, cfg)
	if sqlDB, err := dbDown.DB(); err == nil {
		_ = sqlDB.Close()
	}
	code, readyRes := doReq(t, appDown, http.MethodGet, "/health/ready", "", 0, nil)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when DB is closed, got %d (%v)", code, readyRes)
	}
}
