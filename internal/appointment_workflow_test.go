package internal_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestAppointmentWorkflowRepairAndE2E(t *testing.T) {
	app, _ := setupTestApp(t)
	ts := time.Now().UnixNano()

	// Create 2 independent organizations: Org 1 and Org 2
	createOrg := func(name, slug, email string) (uint, uint, string) {
		_, res := doReq(t, app, http.MethodPost, "/api/v1/organizations/register", "", 0, map[string]any{
			"organization_name": name, "slug": slug, "branch_name": "Branch A",
			"owner_name": name + " Owner", "owner_email": email, "owner_password": "password123",
		})
		orgID := uint(res["organization"].(map[string]any)["id"].(float64))
		branchID := uint(res["branch"].(map[string]any)["id"].(float64))
		_, lRes := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
			"email": email, "password": "password123",
		})
		return orgID, branchID, lRes["token"].(string)
	}

	org1ID, branch1ID, owner1Tok := createOrg("Care Clinic", fmt.Sprintf("care-%d", ts), fmt.Sprintf("care-%d@test.local", ts))
	org2ID, _, owner2Tok := createOrg("Other Clinic", fmt.Sprintf("other-%d", ts), fmt.Sprintf("other-%d@test.local", ts))

	// Create Branch B in Org 1
	code, b2Res := doReq(t, app, http.MethodPost, "/api/v1/org/branches", owner1Tok, org1ID, map[string]any{
		"name": "Branch B", "address": "200 Oak St",
	})
	if code != http.StatusCreated {
		t.Fatalf("create branch B failed: %d", code)
	}
	branch2ID := uint(b2Res["branch"].(map[string]any)["id"].(float64))

	// Add Doctor 1 (assigned to Branch A) and Receptionist
	docEmail := fmt.Sprintf("dr1-%d@test.local", ts)
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/org/members", owner1Tok, org1ID, map[string]any{
		"name": "Dr. One", "email": docEmail, "password": "password123",
		"role": "doctor", "branch_id": branch1ID, "specialization": "General", "avg_consult_minutes": 30,
	})
	_, docsRes := doReq(t, app, http.MethodGet, "/api/v1/org/doctors", owner1Tok, org1ID, nil)
	doc1ID := uint(docsRes["doctors"].([]any)[0].(map[string]any)["id"].(float64))

	recEmail := fmt.Sprintf("rec1-%d@test.local", ts)
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/org/members", owner1Tok, org1ID, map[string]any{
		"name": "Recep One", "email": recEmail, "password": "password123",
		"role": "receptionist", "branch_id": branch1ID,
	})
	_, recLogin := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": recEmail, "password": "password123",
	})
	recTok := recLogin["token"].(string)

	_, drLogin := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{
		"email": docEmail, "password": "password123",
	})
	drTok := drLogin["token"].(string)

	targetDay := time.Now().UTC().Add(48 * time.Hour)
	weekday := int(targetDay.Weekday())
	dateStr := targetDay.Format("2006-01-02")

	// 1. Doctor creates 1 valid weekly shift (09:00-12:30 with 12:00-12:30 break)
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", doc1ID), drTok, org1ID, map[string]any{
		"branch_id": branch1ID, "day_of_week": weekday, "start_time": "09:00", "end_time": "12:30", "slot_duration_minutes": 30,
		"breaks": []map[string]any{{"start_time": "12:00", "end_time": "12:30", "label": "Break"}},
	})
	if code != http.StatusCreated {
		t.Fatalf("1. expected 201 for valid shift, got %d", code)
	}

	// 2. Exact duplicate shift is rejected (409)
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", doc1ID), drTok, org1ID, map[string]any{
		"branch_id": branch1ID, "day_of_week": weekday, "start_time": "09:00", "end_time": "12:30", "slot_duration_minutes": 30,
	})
	if code != http.StatusConflict {
		t.Fatalf("2. expected 409 for duplicate shift, got %d", code)
	}

	// 3. Overlapping shift is rejected (409)
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", doc1ID), drTok, org1ID, map[string]any{
		"branch_id": branch1ID, "day_of_week": weekday, "start_time": "11:00", "end_time": "14:00", "slot_duration_minutes": 30,
	})
	if code != http.StatusConflict {
		t.Fatalf("3. expected 409 for overlapping shift, got %d", code)
	}

	// 4. Second legitimate shift on same day (13:30-15:00) is accepted (201)
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", doc1ID), drTok, org1ID, map[string]any{
		"branch_id": branch1ID, "day_of_week": weekday, "start_time": "13:30", "end_time": "15:00", "slot_duration_minutes": 30,
	})
	if code != http.StatusCreated {
		t.Fatalf("4. expected 201 for second non-overlapping shift, got %d", code)
	}

	// 5. Break outside shift is rejected (400)
	otherWeekday := (weekday + 1) % 7
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/schedules", doc1ID), drTok, org1ID, map[string]any{
		"branch_id": branch1ID, "day_of_week": otherWeekday, "start_time": "09:00", "end_time": "12:00", "slot_duration_minutes": 30,
		"breaks": []map[string]any{{"start_time": "08:00", "end_time": "09:30", "label": "Invalid"}},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("5. expected 400 for break outside shift, got %d", code)
	}

	// 6. Holiday produces 0 slots with explanation
	holDay := targetDay.Add(7 * 24 * time.Hour).Format("2006-01-02")
	_, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/exceptions", doc1ID), owner1Tok, org1ID, map[string]any{
		"exception_date": holDay, "type": "holiday", "reason": "National Holiday",
	})
	_, holRes := doReq(t, app, http.MethodGet,
		fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", org1ID, doc1ID, branch1ID, holDay),
		"", 0, nil)
	if len(holRes["slots"].([]any)) != 0 || holRes["reason"] != "Clinic is closed for a holiday." {
		t.Fatalf("6. expected 0 holiday slots with reason, got %v", holRes)
	}

	// 7. Leave produces 0 slots with explanation
	leaveDay := targetDay.Add(14 * 24 * time.Hour).Format("2006-01-02")
	_, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/doctors/%d/exceptions", doc1ID), drTok, org1ID, map[string]any{
		"exception_date": leaveDay, "type": "leave", "reason": "Personal Leave",
	})
	_, leaveRes := doReq(t, app, http.MethodGet,
		fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", org1ID, doc1ID, branch1ID, leaveDay),
		"", 0, nil)
	if len(leaveRes["slots"].([]any)) != 0 || leaveRes["reason"] != "Doctor is on leave." {
		t.Fatalf("7. expected 0 leave slots with reason, got %v", leaveRes)
	}

	// 8 & 10. Normal working day: 09:00-12:30 minus 12:00-12:30 (6 slots) + 13:30-15:00 (3 slots) = 9 slots
	_, normalRes := doReq(t, app, http.MethodGet,
		fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", org1ID, doc1ID, branch1ID, dateStr),
		"", 0, nil)
	slots := normalRes["slots"].([]any)
	if len(slots) != 9 {
		t.Fatalf("8/10. expected 9 slots (6+3, break excluded), got %d", len(slots))
	}

	// 14. Wrong branch/doctor combination returns reason "Doctor does not work at this branch."
	_, wrongBrRes := doReq(t, app, http.MethodGet,
		fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", org1ID, doc1ID, branch2ID, dateStr),
		"", 0, nil)
	if len(wrongBrRes["slots"].([]any)) != 0 || wrongBrRes["reason"] != "Doctor does not work at this branch." {
		t.Fatalf("14. expected branch mismatch reason, got %v", wrongBrRes)
	}

	// Register 2 patients in Org 1
	p1Email := fmt.Sprintf("wf-p1-%d@test.local", ts)
	p2Email := fmt.Sprintf("wf-p2-%d@test.local", ts)
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name": "Pat 1", "email": p1Email, "password": "password123", "confirm_password": "password123", "organization_id": org1ID,
	})
	_, _ = doReq(t, app, http.MethodPost, "/api/v1/auth/register", "", 0, map[string]any{
		"name": "Pat 2", "email": p2Email, "password": "password123", "confirm_password": "password123", "organization_id": org1ID,
	})
	_, p1L := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{"email": p1Email, "password": "password123"})
	_, p2L := doReq(t, app, http.MethodPost, "/api/v1/auth/login", "", 0, map[string]any{"email": p2Email, "password": "password123"})
	p1Tok := p1L["token"].(string)
	p2Tok := p2L["token"].(string)

	// 11 & 12. Patient 1 books slot[0]; Patient 2 cannot book slot[0] (409)
	slot0 := slots[0].(map[string]any)["start_at"].(string)
	code, b1Res := doReq(t, app, http.MethodPost, "/api/v1/org/appointments", p1Tok, org1ID, map[string]any{
		"branch_id": branch1ID, "doctor_id": doc1ID, "start_at": slot0,
	})
	if code != http.StatusCreated {
		t.Fatalf("11. patient 1 booking failed: %d", code)
	}
	appt1ID := uint(b1Res["appointment"].(map[string]any)["id"].(float64))

	code, _ = doReq(t, app, http.MethodPost, "/api/v1/org/appointments", p2Tok, org1ID, map[string]any{
		"branch_id": branch1ID, "doctor_id": doc1ID, "start_at": slot0,
	})
	if code != http.StatusConflict {
		t.Fatalf("12. expected 409 for double booking, got %d", code)
	}

	// 9. Existing appointment is excluded from slots (now 8 slots)
	_, afterBookRes := doReq(t, app, http.MethodGet,
		fmt.Sprintf("/api/v1/public/organizations/%d/doctors/%d/slots?branch_id=%d&date=%s", org1ID, doc1ID, branch1ID, dateStr),
		"", 0, nil)
	if len(afterBookRes["slots"].([]any)) != 8 {
		t.Fatalf("9. expected 8 slots after booking, got %d", len(afterBookRes["slots"].([]any)))
	}

	// 13. Five concurrent requests for slot[1] -> exactly 1 201 and 4 409
	slot1 := slots[1].(map[string]any)["start_at"].(string)
	var wg sync.WaitGroup
	concCodes := make([]int, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			tok := p1Tok
			if idx%2 == 1 {
				tok = p2Tok
			}
			c, _ := doReq(t, app, http.MethodPost, "/api/v1/org/appointments", tok, org1ID, map[string]any{
				"branch_id": branch1ID, "doctor_id": doc1ID, "start_at": slot1,
			})
			concCodes[idx] = c
		}(i)
	}
	wg.Wait()
	c201, c409 := 0, 0
	for _, c := range concCodes {
		if c == http.StatusCreated {
			c201++
		} else if c == http.StatusConflict {
			c409++
		}
	}
	if c201 != 1 || c409 != 4 {
		t.Fatalf("13. expected 1x201 and 4x409 on 5 concurrent bookings, got %v", concCodes)
	}

	// 16, 17, 18. Receptionist checks in, Doctor calls, starts & completes consultation -> statuses synced
	code, ciRes := doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/appointments/%d/check-in", appt1ID), recTok, org1ID, nil)
	if code != http.StatusCreated {
		t.Fatalf("16. check-in failed: %d", code)
	}
	qID := uint(ciRes["queue_entry"].(map[string]any)["id"].(float64))

	code, _ = doReq(t, app, http.MethodPost, "/api/v1/org/queues/call-next", drTok, org1ID, map[string]any{"branch_id": branch1ID})
	if code != http.StatusOK {
		t.Fatalf("17. call-next failed: %d", code)
	}
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/queues/%d/start", qID), drTok, org1ID, nil)
	if code != http.StatusOK {
		t.Fatalf("17. start failed: %d", code)
	}
	code, _ = doReq(t, app, http.MethodPost, fmt.Sprintf("/api/v1/org/queues/%d/complete", qID), drTok, org1ID, nil)
	if code != http.StatusOK {
		t.Fatalf("17. complete failed: %d", code)
	}

	_, p1Appts := doReq(t, app, http.MethodGet, "/api/v1/org/appointments", p1Tok, org1ID, nil)
	foundCompleted := false
	for _, item := range p1Appts["appointments"].([]any) {
		m := item.(map[string]any)
		if uint(m["id"].(float64)) == appt1ID && m["status"] == "completed" {
			foundCompleted = true
		}
	}
	if !foundCompleted {
		t.Fatalf("18. expected appointment %d to be completed in patient view", appt1ID)
	}

	// 19. Org 2 isolation check
	_, org2Appts := doReq(t, app, http.MethodGet, "/api/v1/org/appointments", owner2Tok, org2ID, nil)
	if len(org2Appts["appointments"].([]any)) != 0 {
		t.Fatalf("expected 0 appointments in Org 2")
	}
}
