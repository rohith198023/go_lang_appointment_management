package internal_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"project/internal/database"
	"project/internal/models"

	"gorm.io/gorm"
)

func TestMultiOrgPatientWorkflows(t *testing.T) {
	app, db := setupTestApp(t)
	ts := time.Now().UnixNano()

	// Super Admin token for org suspension test
	_, superLogin := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": "chavapavankumar1234@gmail.com", "password": "pavango",
	})
	superToken := superLogin["token"].(string)

	// Create 4 organizations: Apollo, Sunrise, Metro, and UnjoinedOrg
	createOrg := func(name, slug, email string) (uint, uint, string) {
		c, res := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
			"organization_name": name, "slug": slug,
			"owner_name": name + " Owner", "owner_email": email, "owner_password": "password123",
		})
		if c != http.StatusCreated {
			t.Fatalf("create org %s failed: %d %v", name, c, res)
		}
		orgID := uint(res["organization"].(map[string]any)["id"].(float64))
		branchID := uint(res["branch"].(map[string]any)["id"].(float64))
		_, lRes := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
			"email": email, "password": "password123",
		})
		return orgID, branchID, lRes["token"].(string)
	}

	apolloID, apolloBranchID, apolloOwnerTok := createOrg("Apollo Hospital", fmt.Sprintf("apollo-%d", ts), fmt.Sprintf("apollo-%d@test.local", ts))
	sunriseID, _, _ := createOrg("Sunrise Health", fmt.Sprintf("sunrise-%d", ts), fmt.Sprintf("sunrise-%d@test.local", ts))
	metroID, _, _ := createOrg("Metro Care", fmt.Sprintf("metro-%d", ts), fmt.Sprintf("metro-%d@test.local", ts))
	unjoinedID, _, _ := createOrg("Unjoined Clinic", fmt.Sprintf("unjoined-%d", ts), fmt.Sprintf("unjoined-%d@test.local", ts))

	// Test 1: New patient registers with Apollo Hospital
	patEmail := fmt.Sprintf("multi-pat-%d@test.local", ts)
	code, regRes := doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name":             "Multi Org Patient",
		"email":            patEmail,
		"phone":            "555-9001",
		"password":         "password123",
		"confirm_password": "password123",
		"organization_id":  apolloID,
	})
	if code != http.StatusCreated {
		t.Fatalf("Test 1 failed: %d %v", code, regRes)
	}
	patUserID := uint(regRes["user"].(map[string]any)["id"].(float64))

	var patCount int64
	_ = database.WithTenantTx(db, apolloID, func(tx *gorm.DB) error {
		return tx.Model(&models.OrgPatient{}).Where("organization_id = ? AND user_id = ?", apolloID, patUserID).Count(&patCount).Error
	})
	if patCount != 1 {
		t.Fatalf("Test 1 expected 1 OrgPatient in Apollo, got %d", patCount)
	}

	// Test 2: Patient belongs to 1 org -> login auto-selects Apollo
	code, login1 := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": patEmail, "password": "password123",
	})
	if code != http.StatusOK {
		t.Fatalf("Test 2 login failed: %d", code)
	}
	if login1["active_org_id"] == nil || uint(login1["active_org_id"].(float64)) != apolloID {
		t.Fatalf("Test 2 expected active_org_id=%d, got %v", apolloID, login1["active_org_id"])
	}
	patTok := login1["token"].(string)

	// Add doctor, schedule & book appointment in Apollo to test Test 11 data isolation later
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/org/members", apolloOwnerTok, apolloID, map[string]any{
		"name": "Dr. Apollo", "email": fmt.Sprintf("dr-apollo-%d@test.local", ts),
		"password": "password123", "role": "doctor", "branch_id": apolloBranchID,
	})
	_, docsApollo := doReq(t, app, http.MethodGet, "/api/v1/org/doctors", apolloOwnerTok, apolloID, nil)
	docApolloID := uint(docsApollo["doctors"].([]any)[0].(map[string]any)["id"].(float64))
	day := time.Now().UTC().Add(48 * time.Hour)
	_, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", docApolloID), apolloOwnerTok, apolloID, map[string]any{
		"branch_id": apolloBranchID, "day_of_week": int(day.Weekday()),
		"start_time": "09:00", "end_time": "11:00", "slot_duration_minutes": 30,
	})
	_, slotsApollo := doReq(t, app, http.MethodGet,
		fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", apolloID, docApolloID, apolloBranchID, day.Format("2006-01-02")),
		"", 0, nil)
	slot1 := slotsApollo["slots"].([]any)[0].(map[string]any)["start_at"].(string)
	code, _ = doReq(t, app, http.MethodPost, "/api/v1/org/appointments", patTok, apolloID, map[string]any{
		"branch_id": apolloBranchID, "doctor_id": docApolloID, "start_at": slot1,
	})
	if code != http.StatusCreated {
		t.Fatalf("Apollo booking failed: %d", code)
	}

	// Test 3: Patient joins Sunrise and Metro (now 3 orgs) -> login returns 3 memberships & nil active_org_id
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/org/join-patient", patTok, 0, map[string]any{"organization_id": sunriseID})
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/org/join-patient", patTok, 0, map[string]any{"organization_id": metroID})

	code, login3 := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": patEmail, "password": "password123",
	})
	if code != http.StatusOK {
		t.Fatalf("Test 3 login failed: %d", code)
	}
	memberships3 := login3["memberships"].([]any)
	if len(memberships3) != 3 {
		t.Fatalf("Test 3 expected 3 memberships, got %d", len(memberships3))
	}
	if login3["active_org_id"] != nil {
		t.Fatalf("Test 3 expected nil active_org_id for multi-org user, got %v", login3["active_org_id"])
	}
	patTok3 := login3["token"].(string)

	// Test 4 & Test 11: Switch from Apollo to Sunrise -> new context applied & Apollo appointments not returned
	code, swRes := doReq(t, app, http.MethodPost, "/api/v1/auth/switch-organization", patTok3, 0, map[string]any{
		"organization_id": sunriseID,
	})
	if code != http.StatusOK || uint(swRes["active_org_id"].(float64)) != sunriseID {
		t.Fatalf("Test 4 switch to Sunrise failed: %d %v", code, swRes)
	}
	sunriseTok := swRes["token"].(string)
	code, sunriseAppts := doReq(t, app, http.MethodGet, "/api/v1/org/appointments", sunriseTok, sunriseID, nil)
	if code != http.StatusOK || len(sunriseAppts["appointments"].([]any)) != 0 {
		t.Fatalf("Test 11 expected 0 Apollo appointments in Sunrise context, got %v", sunriseAppts)
	}

	// Test 5: Attempt to switch to Unjoined Clinic -> 403
	code, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/switch-organization", sunriseTok, 0, map[string]any{
		"organization_id": unjoinedID,
	})
	if code != http.StatusForbidden {
		t.Fatalf("Test 5 expected 403 switching to unjoined org, got %d", code)
	}

	// Test 6: Attempt to access Unjoined Clinic appointments via header -> 403
	code, _ = doReq(t, app, http.MethodGet, "/api/v1/org/appointments", sunriseTok, unjoinedID, nil)
	if code != http.StatusForbidden {
		t.Fatalf("Test 6 expected 403 on cross-tenant header access, got %d", code)
	}

	// Test 7: Patient with 0 memberships -> login returns 0 memberships and nil active_org_id
	zeroEmail := fmt.Sprintf("zero-%d@test.local", ts)
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name": "Zero Org", "email": zeroEmail, "password": "password123", "confirm_password": "password123",
	})
	_, zeroLogin := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": zeroEmail, "password": "password123",
	})
	if len(zeroLogin["memberships"].([]any)) != 0 || zeroLogin["active_org_id"] != nil {
		t.Fatalf("Test 7 expected 0 memberships and nil active_org_id, got %v", zeroLogin)
	}

	// Test 8: Suspend Metro -> access denied (403)
	_, _ = doReq(t, app, http.MethodPatch, fmt.Sprintf("/api/v1/platform/organizations/%d/status", metroID), superToken, 0, map[string]any{
		"status": "suspended",
	})
	code, _ = doReq(t, app, http.MethodGet, "/api/v1/org/appointments", sunriseTok, metroID, nil)
	if code != http.StatusForbidden {
		t.Fatalf("Test 8 expected 403 for suspended org, got %d", code)
	}

	// Test 9: Revoke patient membership in Sunrise while session is active -> next request returns 403
	if err := database.WithTenantTx(db, sunriseID, func(tx *gorm.DB) error {
		return tx.Model(&models.OrganizationMembership{}).
			Where("organization_id = ? AND user_id = ?", sunriseID, patUserID).
			Update("status", "inactive").Error
	}); err != nil {
		t.Fatalf("Test 9 revoke membership: %v", err)
	}
	code, _ = doReq(t, app, http.MethodGet, "/api/v1/org/appointments", sunriseTok, sunriseID, nil)
	if code != http.StatusForbidden {
		t.Fatalf("Test 9 expected 403 after membership revocation, got %d", code)
	}

	// Test 10: Concurrent registration for same email -> only 1 User created, no duplicates
	concEmail := fmt.Sprintf("conc-reg-%d@test.local", ts)
	var wg sync.WaitGroup
	regCodes := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			c, _ := doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
				"name": "Conc User", "email": concEmail, "password": "password123",
				"confirm_password": "password123", "organization_id": apolloID,
			})
			regCodes[idx] = c
		}(i)
	}
	wg.Wait()
	var concUsers int64
	db.Model(&models.User{}).Where("email = ?", concEmail).Count(&concUsers)
	if concUsers != 1 {
		t.Fatalf("Test 10 expected exactly 1 User on concurrent registration, got %d (codes=%v)", concUsers, regCodes)
	}

	// Test 12: Existing Doctor, Receptionist, Org Admin, and Super Admin flows still work
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/org/members", apolloOwnerTok, apolloID, map[string]any{
		"name": "Recep Apollo", "email": fmt.Sprintf("rec-apollo-%d@test.local", ts),
		"password": "password123", "role": "receptionist", "branch_id": apolloBranchID,
	})
	code, recLogin := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": fmt.Sprintf("rec-apollo-%d@test.local", ts), "password": "password123",
	})
	if code != http.StatusOK || recLogin["token"] == nil {
		t.Fatalf("Test 12 receptionist login failed: %d", code)
	}
	code, drLogin := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": fmt.Sprintf("dr-apollo-%d@test.local", ts), "password": "password123",
	})
	if code != http.StatusOK || drLogin["token"] == nil {
		t.Fatalf("Test 12 doctor login failed: %d", code)
	}
}

func TestMultiOrgSecurityEdgeCases(t *testing.T) {
	app, db := setupTestApp(t)
	ts := time.Now().UnixNano()

	// Create Org 1 and Org 2
	createOrg := func(name, slug, email string) (uint, uint, string) {
		_, res := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
			"organization_name": name, "slug": slug,
			"owner_name": name + " Owner", "owner_email": email, "owner_password": "password123",
		})
		orgID := uint(res["organization"].(map[string]any)["id"].(float64))
		branchID := uint(res["branch"].(map[string]any)["id"].(float64))
		_, lRes := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
			"email": email, "password": "password123",
		})
		return orgID, branchID, lRes["token"].(string)
	}
	org1ID, _, _ := createOrg("Edge Org 1", fmt.Sprintf("edge1-%d", ts), fmt.Sprintf("edge1-%d@test.local", ts))
	org2ID, _, _ := createOrg("Edge Org 2", fmt.Sprintf("edge2-%d", ts), fmt.Sprintf("edge2-%d@test.local", ts))

	// 1. Inactive / unverified user cannot login
	pendingEmail := fmt.Sprintf("pending-%d@test.local", ts)
	_, regPending := doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name": "Pending User", "email": pendingEmail, "password": "password123", "confirm_password": "password123",
	})
	pendingID := uint(regPending["user"].(map[string]any)["id"].(float64))
	db.Model(&models.User{}).Where("id = ?", pendingID).Update("status", "pending_verification")
	code, _ := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": pendingEmail, "password": "password123",
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for pending_verification user login, got %d", code)
	}

	// 2. Register active user with 0 orgs & test concurrent join-patient to Org 1
	patEmail := fmt.Sprintf("edge-pat-%d@test.local", ts)
	_, regPat := doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name": "Edge Patient", "email": patEmail, "password": "password123", "confirm_password": "password123",
	})
	patUserID := uint(regPat["user"].(map[string]any)["id"].(float64))
	_, loginRes := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": patEmail, "password": "password123",
	})
	tok := loginRes["token"].(string)

	var wg sync.WaitGroup
	joinCodes := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			c, _ := doReq(t, app, http.MethodPost, "/api/v1/org/join-patient", tok, 0, map[string]any{"organization_id": org1ID})
			joinCodes[idx] = c
		}(i)
	}
	wg.Wait()
	if joinCodes[0] != http.StatusOK || joinCodes[1] != http.StatusOK {
		t.Fatalf("expected both concurrent join-patient requests to succeed idempotently, got %v", joinCodes)
	}
	var memCount, patCount int64
	if err := database.WithTenantTx(db, org1ID, func(tx *gorm.DB) error {
		if err := tx.Model(&models.OrganizationMembership{}).Where("organization_id = ? AND user_id = ?", org1ID, patUserID).Count(&memCount).Error; err != nil {
			return err
		}
		return tx.Model(&models.OrgPatient{}).Where("organization_id = ? AND user_id = ?", org1ID, patUserID).Count(&patCount).Error
	}); err != nil {
		t.Fatalf("verify concurrent join counts: %v", err)
	}
	if memCount != 1 || patCount != 1 {
		t.Fatalf("expected 1 membership and 1 org_patient after concurrent join, got mem=%d pat=%d", memCount, patCount)
	}

	// Join Org 2 as well
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/org/join-patient", tok, 0, map[string]any{"organization_id": org2ID})

	// 3. Concurrent switch-organization with same JWT -> only 1 succeeds, other gets 401
	swCodes := make([]int, 2)
	var newTok string
	var mu sync.Mutex
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			target := org1ID
			if idx == 1 {
				target = org2ID
			}
			c, res := doReq(t, app, http.MethodPost, "/api/v1/auth/switch-organization", tok, 0, map[string]any{"organization_id": target})
			mu.Lock()
			swCodes[idx] = c
			if c == http.StatusOK {
				newTok = res["token"].(string)
			}
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	okCount, unauthCount := 0, 0
	for _, c := range swCodes {
		if c == http.StatusOK {
			okCount++
		} else if c == http.StatusUnauthorized {
			unauthCount++
		}
	}
	if okCount != 1 || unauthCount != 1 {
		t.Fatalf("expected 1 OK and 1 401 on concurrent switch-organization, got %v", swCodes)
	}

	// 4. Old JWT is revoked after switch-organization
	code, _ = doReq(t, app, http.MethodGet, "/api/v1/auth/me", tok, 0, nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when reusing old JWT after org switch, got %d", code)
	}

	// 5. Patient RBAC checks (must receive 403 on staff/admin/doctor routes)
	// Ensure newTok is in org1ID
	_, sw1 := doReq(t, app, http.MethodPost, "/api/v1/auth/switch-organization", newTok, 0, map[string]any{"organization_id": org1ID})
	org1Tok := sw1["token"].(string)

	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/org/patients", nil},
		{http.MethodPatch, "/api/v1/org/members/1", map[string]any{"role": "org_admin"}},
		{http.MethodPost, "/api/v1/org/queues/call-next", map[string]any{"doctor_id": 1, "branch_id": 1}},
	} {
		c, _ := doReq(t, app, tc.method, tc.path, org1Tok, org1ID, tc.body)
		if c != http.StatusForbidden {
			t.Fatalf("expected 403 for patient calling %s %s, got %d", tc.method, tc.path, c)
		}
	}
}
