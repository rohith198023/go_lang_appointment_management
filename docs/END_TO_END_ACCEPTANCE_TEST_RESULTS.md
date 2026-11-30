# End-to-End Acceptance Test Results — CareQueue

**Date:** 2026-11-30  
**Test Suite:** `TestAppointmentWorkflowRepairAndE2E` (`carequeue_app` `NOSUPERUSER`, `NOBYPASSRLS`)  

---

## 1. Executed Scenarios & Results

| # | Scenario | Result |
| :----- | :----- | :----- |
| 1 | Doctor creates valid weekly shift (`09:00–12:30`, break `12:00–12:30`) | **PASS** (`201 Created`) |
| 2 | Exact duplicate shift rejected | **PASS** (`409 Conflict`) |
| 3 | Overlapping shift (`11:00–14:00`) rejected | **PASS** (`409 Conflict`) |
| 4 | Second legitimate shift on same day (`13:30–15:00`) accepted | **PASS** (`201 Created`) |
| 5 | Break outside shift (`08:00–09:30`) rejected | **PASS** (`400 Bad Request`) |

| 6 | Holiday produces 0 slots + `"Clinic is closed for a holiday."` | **PASS** |
| 7 | Doctor leave produces 0 slots + `"Doctor is on leave."` | **PASS** |
| 8 & 10 | Normal day slots exclude breaks (`6 + 3 = 9` slots) | **PASS** |
| 9 | Booked slot excluded from subsequent availability (`8` slots left) | **PASS** |
| 11 | Patient 1 books available slot | **PASS** (`201 Created`) |
| 12 | Patient 2 cannot book same slot | **PASS** (`409 Conflict`) |
| 13 | 5 concurrent requests for 1 slot → 1 `201`, 4 `409` | **PASS** |
| 14 | Wrong branch/doctor combination → `"Doctor does not work at this branch."` | **PASS** |
| 16–18 | Receptionist check-in → Doctor call-next, start & complete → patient sees `completed` | **PASS** |
| 19 | Cross-organization isolation (`Org 2` sees `0` appointments) | **PASS** |

## 2. Static & Build Verification
- `gofmt`, `go vet ./...`, `go build -o carequeue-api.exe .` — **PASS**
- `cd frontend && npx tsc --noEmit && npm run lint && npm run build` — **PASS** (`0` errors)


































