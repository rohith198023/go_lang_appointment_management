package services

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"project/internal/models"

	"gorm.io/gorm"
)

var (
	ErrScheduleConflict = errors.New("schedule overlaps with an existing shift")
	ErrScheduleInvalid  = errors.New("invalid schedule or break time range")
)

type TimeSlot struct {
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
	Label   string    `json:"label"`
}

type SlotAvailabilityResult struct {
	Slots  []TimeSlot `json:"slots"`
	Reason string     `json:"reason,omitempty"`
}

type timeWindow struct {
	start time.Time
	end   time.Time
}

func loadLocation(tz string) *time.Location {
	if tz == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return loc
}

func parseClockOnDate(dateStr, hhmm string, loc *time.Location) (time.Time, error) {
	return time.ParseInLocation("2006-01-02 15:04", fmt.Sprintf("%s %s", dateStr, hhmm), loc)
}

func parseHHMMMinutes(hhmm string) (int, error) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return 0, err
	}
	return t.Hour()*60 + t.Minute(), nil
}

func overlaps(aStart, aEnd, bStart, bEnd time.Time) bool {
	return aStart.Before(bEnd) && aEnd.After(bStart)
}

type CreateScheduleInput struct {
	OrganizationID      uint
	DoctorID            uint
	BranchID            uint
	DayOfWeek           int
	StartTime           string
	EndTime             string
	SlotDurationMinutes int
	Breaks              []struct {
		StartTime string
		EndTime   string
		Label     string
	}
}

func validateScheduleWindow(tx *gorm.DB, in CreateScheduleInput, excludeScheduleID uint) error {
	if in.DayOfWeek < 0 || in.DayOfWeek > 6 {
		return fmt.Errorf("%w: day_of_week must be between 0 and 6", ErrScheduleInvalid)
	}
	shStart, err1 := parseHHMMMinutes(in.StartTime)
	shEnd, err2 := parseHHMMMinutes(in.EndTime)
	if err1 != nil || err2 != nil || shEnd <= shStart {
		return fmt.Errorf("%w: end_time must be after start_time (HH:MM)", ErrScheduleInvalid)
	}
	if in.SlotDurationMinutes < 5 || in.SlotDurationMinutes > (shEnd-shStart) {
		return fmt.Errorf("%w: slot_duration_minutes must be between 5 and shift duration", ErrScheduleInvalid)
	}

	type minRange struct{ start, end int }
	var breakRanges []minRange
	for _, b := range in.Breaks {
		if b.StartTime == "" && b.EndTime == "" {
			continue
		}
		bs, e1 := parseHHMMMinutes(b.StartTime)
		be, e2 := parseHHMMMinutes(b.EndTime)
		if e1 != nil || e2 != nil || be <= bs {
			return fmt.Errorf("%w: break end_time must be after start_time", ErrScheduleInvalid)
		}
		if bs < shStart || be > shEnd {
			return fmt.Errorf("%w: break %s-%s must fall within shift %s-%s", ErrScheduleInvalid, b.StartTime, b.EndTime, in.StartTime, in.EndTime)
		}
		breakRanges = append(breakRanges, minRange{bs, be})
	}
	sort.Slice(breakRanges, func(i, j int) bool { return breakRanges[i].start < breakRanges[j].start })
	for i := 1; i < len(breakRanges); i++ {
		if breakRanges[i].start < breakRanges[i-1].end {
			return fmt.Errorf("%w: break periods cannot overlap", ErrScheduleInvalid)
		}
	}

	var existing []models.DoctorSchedule
	q := tx.Where("organization_id = ? AND doctor_id = ? AND branch_id = ? AND day_of_week = ? AND is_active = ?",
		in.OrganizationID, in.DoctorID, in.BranchID, in.DayOfWeek, true)
	if excludeScheduleID > 0 {
		q = q.Where("id <> ?", excludeScheduleID)
	}
	if err := q.Find(&existing).Error; err != nil {
		return err
	}
	for _, ex := range existing {
		exStart, e1 := parseHHMMMinutes(ex.StartTime)
		exEnd, e2 := parseHHMMMinutes(ex.EndTime)
		if e1 != nil || e2 != nil {
			continue
		}
		if shStart < exEnd && shEnd > exStart {
			return fmt.Errorf("%w: overlaps with existing shift %s-%s", ErrScheduleConflict, ex.StartTime, ex.EndTime)
		}
	}
	return nil
}

// ValidateAndCreateSchedule enforces non-overlapping shifts and valid breaks before persisting.
func ValidateAndCreateSchedule(tx *gorm.DB, in CreateScheduleInput) (*models.DoctorSchedule, error) {
	if err := validateScheduleWindow(tx, in, 0); err != nil {
		return nil, err
	}

	schedule := models.DoctorSchedule{
		OrganizationID:      in.OrganizationID,
		DoctorID:            in.DoctorID,
		BranchID:            in.BranchID,
		DayOfWeek:           in.DayOfWeek,
		StartTime:           in.StartTime,
		EndTime:             in.EndTime,
		SlotDurationMinutes: in.SlotDurationMinutes,
		IsActive:            true,
	}
	if err := tx.Create(&schedule).Error; err != nil {
		return nil, err
	}
	for _, b := range in.Breaks {
		if b.StartTime != "" && b.EndTime != "" {
			if err := tx.Create(&models.ScheduleBreak{
				OrganizationID: in.OrganizationID,
				ScheduleID:     schedule.ID,
				StartTime:      b.StartTime,
				EndTime:        b.EndTime,
				Label:          b.Label,
			}).Error; err != nil {
				return nil, err
			}
		}
	}

	// Ensure doctor is linked to this branch in doctor_branches
	_ = tx.Exec(`INSERT INTO doctor_branches (org_doctor_id, branch_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, in.DoctorID, in.BranchID).Error

	return &schedule, nil
}

// ValidateAndUpdateSchedule updates an existing schedule shift and replaces its breaks after overlap/boundary validation.
func ValidateAndUpdateSchedule(tx *gorm.DB, scheduleID uint, in CreateScheduleInput) (*models.DoctorSchedule, error) {
	var schedule models.DoctorSchedule
	if err := tx.Where("id = ? AND organization_id = ?", scheduleID, in.OrganizationID).First(&schedule).Error; err != nil {
		return nil, fmt.Errorf("schedule not found")
	}
	in.DoctorID = schedule.DoctorID
	if in.BranchID == 0 {
		in.BranchID = schedule.BranchID
	}
	if err := validateScheduleWindow(tx, in, schedule.ID); err != nil {
		return nil, err
	}

	schedule.BranchID = in.BranchID
	schedule.DayOfWeek = in.DayOfWeek
	schedule.StartTime = in.StartTime
	schedule.EndTime = in.EndTime
	schedule.SlotDurationMinutes = in.SlotDurationMinutes
	if err := tx.Save(&schedule).Error; err != nil {
		return nil, err
	}

	if err := tx.Where("organization_id = ? AND schedule_id = ?", in.OrganizationID, schedule.ID).Delete(&models.ScheduleBreak{}).Error; err != nil {
		return nil, err
	}
	for _, b := range in.Breaks {
		if b.StartTime != "" && b.EndTime != "" {
			if err := tx.Create(&models.ScheduleBreak{
				OrganizationID: in.OrganizationID,
				ScheduleID:     schedule.ID,
				StartTime:      b.StartTime,
				EndTime:        b.EndTime,
				Label:          b.Label,
			}).Error; err != nil {
				return nil, err
			}
		}
	}
	_ = tx.Exec(`INSERT INTO doctor_branches (org_doctor_id, branch_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, in.DoctorID, in.BranchID).Error
	return &schedule, nil
}

// CalculateAvailableSlots computes open appointment slots for a doctor at a branch on YYYY-MM-DD.
func CalculateAvailableSlots(db *gorm.DB, org models.Organization, doctorID, branchID uint, dateStr string) ([]TimeSlot, error) {
	res, err := CalculateAvailableSlotsWithReason(db, org, doctorID, branchID, dateStr)
	if err != nil {
		return nil, err
	}
	return res.Slots, nil
}

// CalculateAvailableSlotsWithReason computes open slots and returns a factual reason when empty.
func CalculateAvailableSlotsWithReason(db *gorm.DB, org models.Organization, doctorID, branchID uint, dateStr string) (*SlotAvailabilityResult, error) {
	var branch models.Branch
	if err := db.Where("id = ? AND organization_id = ? AND is_active = ?", branchID, org.ID, true).
		First(&branch).Error; err != nil {
		return nil, fmt.Errorf("branch not found or inactive")
	}

	var doctor models.OrgDoctor
	if err := db.Where("id = ? AND organization_id = ? AND is_active = ?", doctorID, org.ID, true).
		First(&doctor).Error; err != nil {
		return nil, fmt.Errorf("doctor not found or inactive")
	}

	// Check branch assignment if doctor has explicit branch assignments
	var branchAssignCount int64
	db.Table("doctor_branches").Where("org_doctor_id = ?", doctorID).Count(&branchAssignCount)
	if branchAssignCount > 0 {
		var assignedAtBranch int64
		db.Table("doctor_branches").Where("org_doctor_id = ? AND branch_id = ?", doctorID, branchID).Count(&assignedAtBranch)
		if assignedAtBranch == 0 {
			return &SlotAvailabilityResult{
				Slots:  []TimeSlot{},
				Reason: "Doctor does not work at this branch.",
			}, nil
		}
	}

	tz := branch.Timezone
	if tz == "" {
		tz = org.Timezone
	}
	loc := loadLocation(tz)

	targetDate, err := time.ParseInLocation("2006-01-02", dateStr, loc)
	if err != nil {
		return nil, fmt.Errorf("invalid date format, expected YYYY-MM-DD")
	}
	nowInLoc := time.Now().In(loc)
	todayMidnight := time.Date(nowInLoc.Year(), nowInLoc.Month(), nowInLoc.Day(), 0, 0, 0, 0, loc)
	if targetDate.Before(todayMidnight) {
		return &SlotAvailabilityResult{
			Slots:  []TimeSlot{},
			Reason: "Cannot view or book slots for a past date.",
		}, nil
	}
	dayOfWeek := int(targetDate.Weekday())

	// Check exceptions for this date
	var exceptions []models.ScheduleException
	if err := db.Where("organization_id = ? AND doctor_id = ? AND exception_date = ? AND (branch_id IS NULL OR branch_id = ?)",
		org.ID, doctorID, dateStr, branchID).Find(&exceptions).Error; err != nil {
		return nil, err
	}

	var blockedWindows []timeWindow
	var customWindows []timeWindow
	for _, ex := range exceptions {
		switch ex.Type {
		case models.ExceptionHoliday:
			if ex.StartTime == "" || ex.EndTime == "" {
				return &SlotAvailabilityResult{Slots: []TimeSlot{}, Reason: "Clinic is closed for a holiday."}, nil
			}
			s, err1 := parseClockOnDate(dateStr, ex.StartTime, loc)
			e, err2 := parseClockOnDate(dateStr, ex.EndTime, loc)
			if err1 == nil && err2 == nil {
				blockedWindows = append(blockedWindows, timeWindow{start: s, end: e})
			}
		case models.ExceptionLeave:
			if ex.StartTime == "" || ex.EndTime == "" {
				return &SlotAvailabilityResult{Slots: []TimeSlot{}, Reason: "Doctor is on leave."}, nil
			}
			s, err1 := parseClockOnDate(dateStr, ex.StartTime, loc)
			e, err2 := parseClockOnDate(dateStr, ex.EndTime, loc)
			if err1 == nil && err2 == nil {
				blockedWindows = append(blockedWindows, timeWindow{start: s, end: e})
			}
		case models.ExceptionBlocked:
			if ex.StartTime == "" || ex.EndTime == "" {
				return &SlotAvailabilityResult{Slots: []TimeSlot{}, Reason: "Doctor is unavailable on this date."}, nil
			}
			s, err1 := parseClockOnDate(dateStr, ex.StartTime, loc)
			e, err2 := parseClockOnDate(dateStr, ex.EndTime, loc)
			if err1 == nil && err2 == nil {
				blockedWindows = append(blockedWindows, timeWindow{start: s, end: e})
			}
		case models.ExceptionCustomHours:
			s, err1 := parseClockOnDate(dateStr, ex.StartTime, loc)
			e, err2 := parseClockOnDate(dateStr, ex.EndTime, loc)
			if err1 == nil && err2 == nil && e.After(s) {
				customWindows = append(customWindows, timeWindow{start: s, end: e})
			}
		}
	}

	var schedules []models.DoctorSchedule
	if err := db.Preload("Breaks").
		Where("organization_id = ? AND doctor_id = ? AND branch_id = ? AND day_of_week = ? AND is_active = ?",
			org.ID, doctorID, branchID, dayOfWeek, true).
		Order("start_time ASC").
		Find(&schedules).Error; err != nil {
		return nil, err
	}

	type shiftSpec struct {
		start    time.Time
		end      time.Time
		slotMins int
	}
	var shifts []shiftSpec

	defaultSlot := org.DefaultSlotMinutes
	if defaultSlot <= 0 {
		defaultSlot = 15
	}

	if len(customWindows) > 0 {
		for _, w := range customWindows {
			shifts = append(shifts, shiftSpec{start: w.start, end: w.end, slotMins: defaultSlot})
		}
	} else {
		for _, sc := range schedules {
			s, err1 := parseClockOnDate(dateStr, sc.StartTime, loc)
			e, err2 := parseClockOnDate(dateStr, sc.EndTime, loc)
			if err1 != nil || err2 != nil || !e.After(s) {
				continue
			}
			slotMins := sc.SlotDurationMinutes
			if slotMins <= 0 {
				slotMins = defaultSlot
			}
			shifts = append(shifts, shiftSpec{start: s, end: e, slotMins: slotMins})
			for _, br := range sc.Breaks {
				bs, errB1 := parseClockOnDate(dateStr, br.StartTime, loc)
				be, errB2 := parseClockOnDate(dateStr, br.EndTime, loc)
				if errB1 == nil && errB2 == nil && be.After(bs) {
					blockedWindows = append(blockedWindows, timeWindow{start: bs, end: be})
				}
			}
		}
	}

	if len(shifts) == 0 {
		return &SlotAvailabilityResult{
			Slots:  []TimeSlot{},
			Reason: "Doctor has no schedule for this weekday.",
		}, nil
	}

	dayStart := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.Add(24 * time.Hour)
	var existing []models.Appointment
	if err := db.Where(
		"organization_id = ? AND doctor_id = ? AND start_at < ? AND end_at > ? AND status NOT IN ?",
		org.ID, doctorID, dayEnd.UTC(), dayStart.UTC(),
		[]models.AppointmentStatus{models.ApptCancelled, models.ApptRescheduled, models.ApptNoShow},
	).Find(&existing).Error; err != nil {
		return nil, err
	}

	cutoff := time.Now().Add(time.Duration(org.BookingCutoffMinutes) * time.Minute)
	var result []TimeSlot
	pastCutoffCount := 0
	bookedCount := 0

	for _, sh := range shifts {
		dur := time.Duration(sh.slotMins) * time.Minute
		for cursor := sh.start; !cursor.Add(dur).After(sh.end); cursor = cursor.Add(dur) {
			slotEnd := cursor.Add(dur)

			blocked := false
			for _, bw := range blockedWindows {
				if overlaps(cursor, slotEnd, bw.start, bw.end) {
					blocked = true
					break
				}
			}
			if blocked {
				continue
			}

			if cursor.Before(cutoff) {
				pastCutoffCount++
				continue
			}

			taken := false
			for _, ap := range existing {
				if overlaps(cursor.UTC(), slotEnd.UTC(), ap.StartAt.UTC(), ap.EndAt.UTC()) {
					taken = true
					break
				}
			}
			if taken {
				bookedCount++
				continue
			}

			result = append(result, TimeSlot{
				StartAt: cursor.UTC(),
				EndAt:   slotEnd.UTC(),
				Label:   fmt.Sprintf("%s - %s", cursor.Format("15:04"), slotEnd.Format("15:04")),
			})
		}
	}

	reason := ""
	if len(result) == 0 {
		if bookedCount > 0 {
			reason = "All slots are booked."
		} else if pastCutoffCount > 0 {
			reason = "Booking window has closed for this date."
		} else {
			reason = "No open slots available on this date."
		}
	}

	return &SlotAvailabilityResult{
		Slots:  result,
		Reason: reason,
	}, nil
}
