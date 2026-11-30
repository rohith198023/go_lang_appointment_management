package models

import (
	"time"

	"gorm.io/gorm"
)

type OrgRole string

const (
	RoleSuperAdmin   OrgRole = "super_admin"
	RoleOrgOwner     OrgRole = "org_owner"
	RoleOrgAdmin     OrgRole = "org_admin"
	RoleReceptionist OrgRole = "receptionist"
	RoleDoctor       OrgRole = "doctor"
	RolePatient      OrgRole = "patient"
)

type OrgStatus string

const (
	OrgStatusActive    OrgStatus = "active"
	OrgStatusSuspended OrgStatus = "suspended"
)

type AppointmentStatus string

const (
	ApptRequested           AppointmentStatus = "requested"
	ApptPendingConfirmation AppointmentStatus = "pending_confirmation"
	ApptConfirmed           AppointmentStatus = "confirmed"
	ApptCheckedIn           AppointmentStatus = "checked_in"
	ApptWaiting             AppointmentStatus = "waiting"
	ApptInConsultation      AppointmentStatus = "in_consultation"
	ApptCompleted           AppointmentStatus = "completed"
	ApptCancelled           AppointmentStatus = "cancelled"
	ApptNoShow              AppointmentStatus = "no_show"
	ApptRescheduled         AppointmentStatus = "rescheduled"
)

type QueueStatus string

const (
	QueueWaiting        QueueStatus = "waiting"
	QueueCalled         QueueStatus = "called"
	QueueInConsultation QueueStatus = "in_consultation"
	QueueCompleted      QueueStatus = "completed"
	QueueSkipped        QueueStatus = "skipped"
	QueueNoShow         QueueStatus = "no_show"
	QueueCancelled      QueueStatus = "cancelled"
)

type ExceptionType string

const (
	ExceptionLeave       ExceptionType = "leave"
	ExceptionHoliday     ExceptionType = "holiday"
	ExceptionCustomHours ExceptionType = "custom_hours"
	ExceptionBlocked     ExceptionType = "blocked"
)

type User struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	Name         string         `gorm:"not null" json:"name"`
	Email        string         `gorm:"uniqueIndex;not null" json:"email"`
	Phone        string         `gorm:"index" json:"phone"`
	PasswordHash string         `gorm:"not null" json:"-"`
	IsSuperAdmin bool           `gorm:"default:false;not null" json:"is_super_admin"`
	Status       string         `gorm:"default:'active';not null" json:"status"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`

	Memberships []OrganizationMembership `gorm:"foreignKey:UserID" json:"memberships,omitempty"`
}

type UserSession struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	UserID      uint       `gorm:"index;not null" json:"user_id"`
	ActiveOrgID *uint      `gorm:"index" json:"active_org_id"`
	TokenJTI    string     `gorm:"uniqueIndex;not null" json:"token_jti"`
	ExpiresAt   time.Time  `gorm:"not null" json:"expires_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedAt   time.Time  `json:"created_at"`

	User User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
}

type OTPChallenge struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	UserID     uint       `gorm:"index;not null" json:"user_id"`
	Purpose    string     `gorm:"not null" json:"purpose"`
	CodeHash   string     `gorm:"not null" json:"-"`
	Attempts   int        `gorm:"default:0;not null" json:"-"`
	ExpiresAt  time.Time  `gorm:"not null" json:"expires_at"`
	ConsumedAt *time.Time `json:"consumed_at"`
	CreatedAt  time.Time  `json:"created_at"`

	User User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
}

type Organization struct {
	ID                      uint           `gorm:"primaryKey" json:"id"`
	Name                    string         `gorm:"not null" json:"name"`
	Slug                    string         `gorm:"uniqueIndex;not null" json:"slug"`
	Status                  OrgStatus      `gorm:"default:'active';not null;index" json:"status"`
	Timezone                string         `gorm:"default:'UTC';not null" json:"timezone"`
	BookingCutoffMinutes    int            `gorm:"default:30;not null" json:"booking_cutoff_minutes"`
	CancelCutoffMinutes     int            `gorm:"default:60;not null" json:"cancel_cutoff_minutes"`
	AutoConfirmAppointments bool           `gorm:"default:true;not null" json:"auto_confirm_appointments"`
	DefaultSlotMinutes      int            `gorm:"default:15;not null" json:"default_slot_minutes"`
	CreatedAt               time.Time      `json:"created_at"`
	UpdatedAt               time.Time      `json:"updated_at"`
	DeletedAt               gorm.DeletedAt `gorm:"index" json:"-"`

	Branches    []Branch     `gorm:"foreignKey:OrganizationID" json:"branches,omitempty"`
	Departments []Department `gorm:"foreignKey:OrganizationID" json:"departments,omitempty"`
}

type Branch struct {
	ID             uint           `gorm:"primaryKey" json:"id"`
	OrganizationID uint           `gorm:"index;not null" json:"organization_id"`
	Name           string         `gorm:"not null" json:"name"`
	Address        string         `json:"address"`
	Phone          string         `json:"phone"`
	Timezone       string         `gorm:"default:'UTC';not null" json:"timezone"`
	IsActive       bool           `gorm:"default:true;not null" json:"is_active"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`

	Organization Organization `gorm:"foreignKey:OrganizationID;constraint:OnDelete:CASCADE" json:"-"`
}

type Department struct {
	ID             uint           `gorm:"primaryKey" json:"id"`
	OrganizationID uint           `gorm:"index;not null" json:"organization_id"`
	Name           string         `gorm:"not null" json:"name"`
	Description    string         `json:"description"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`

	Organization Organization `gorm:"foreignKey:OrganizationID;constraint:OnDelete:CASCADE" json:"-"`
}

type OrganizationMembership struct {
	ID             uint           `gorm:"primaryKey" json:"id"`
	OrganizationID uint           `gorm:"uniqueIndex:idx_org_user;not null" json:"organization_id"`
	UserID         uint           `gorm:"uniqueIndex:idx_org_user;not null" json:"user_id"`
	Role           OrgRole        `gorm:"index;not null" json:"role"`
	BranchID       *uint          `gorm:"index" json:"branch_id"`
	Status         string         `gorm:"default:'active';not null" json:"status"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`

	Organization Organization `gorm:"foreignKey:OrganizationID;constraint:OnDelete:CASCADE" json:"organization,omitempty"`
	User         User         `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
	Branch       *Branch      `gorm:"foreignKey:BranchID;constraint:OnDelete:SET NULL" json:"branch,omitempty"`
}

type OrgDoctor struct {
	ID                uint           `gorm:"primaryKey" json:"id"`
	OrganizationID    uint           `gorm:"uniqueIndex:idx_doc_org_user;not null" json:"organization_id"`
	UserID            uint           `gorm:"uniqueIndex:idx_doc_org_user;not null" json:"user_id"`
	DepartmentID      *uint          `gorm:"index" json:"department_id"`
	Specialization    string         `gorm:"index;not null" json:"specialization"`
	AvgConsultMinutes int            `gorm:"default:15;not null" json:"avg_consult_minutes"`
	Bio               string         `json:"bio"`
	IsActive          bool           `gorm:"default:true;not null" json:"is_active"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`

	User       User        `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
	Department *Department `gorm:"foreignKey:DepartmentID;constraint:OnDelete:SET NULL" json:"department,omitempty"`
	Branches   []Branch    `gorm:"many2many:doctor_branches;" json:"branches,omitempty"`
}

func (OrgDoctor) TableName() string { return "org_doctors" }

type OrgPatient struct {
	ID             uint           `gorm:"primaryKey" json:"id"`
	OrganizationID uint           `gorm:"index;not null" json:"organization_id"`
	UserID         *uint          `gorm:"index" json:"user_id"`
	Name           string         `gorm:"not null" json:"name"`
	Email          string         `gorm:"index" json:"email"`
	Phone          string         `gorm:"index" json:"phone"`
	DateOfBirth    string         `json:"date_of_birth"`
	Gender         string         `json:"gender"`
	Status         string         `gorm:"default:'active';not null" json:"status"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`

	User *User `gorm:"foreignKey:UserID;constraint:OnDelete:SET NULL" json:"user,omitempty"`
}

func (OrgPatient) TableName() string { return "org_patients" }

type DoctorSchedule struct {
	ID                  uint           `gorm:"primaryKey" json:"id"`
	OrganizationID      uint           `gorm:"index;not null" json:"organization_id"`
	DoctorID            uint           `gorm:"index;not null" json:"doctor_id"`
	BranchID            uint           `gorm:"index;not null" json:"branch_id"`
	DayOfWeek           int            `gorm:"index;not null" json:"day_of_week"` // 0=Sunday .. 6=Saturday
	StartTime           string         `gorm:"not null" json:"start_time"`        // "HH:MM" 24h
	EndTime             string         `gorm:"not null" json:"end_time"`          // "HH:MM" 24h
	SlotDurationMinutes int            `gorm:"default:15;not null" json:"slot_duration_minutes"`
	IsActive            bool           `gorm:"default:true;not null" json:"is_active"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
	DeletedAt           gorm.DeletedAt `gorm:"index" json:"-"`

	Doctor DoctorRef       `gorm:"-" json:"-"`
	Branch Branch          `gorm:"foreignKey:BranchID;constraint:OnDelete:CASCADE" json:"branch,omitempty"`
	Breaks []ScheduleBreak `gorm:"foreignKey:ScheduleID" json:"breaks,omitempty"`
}

// DoctorRef is a placeholder avoided in GORM; OrgDoctor FK is declared via constraint if needed.
type DoctorRef struct{}

type ScheduleBreak struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	OrganizationID uint      `gorm:"index;not null" json:"organization_id"`
	ScheduleID     uint      `gorm:"index;not null" json:"schedule_id"`
	StartTime      string    `gorm:"not null" json:"start_time"` // "HH:MM"
	EndTime        string    `gorm:"not null" json:"end_time"`   // "HH:MM"
	Label          string    `json:"label"`
	CreatedAt      time.Time `json:"created_at"`
}

type ScheduleException struct {
	ID             uint          `gorm:"primaryKey" json:"id"`
	OrganizationID uint          `gorm:"index;not null" json:"organization_id"`
	DoctorID       uint          `gorm:"index;not null" json:"doctor_id"`
	BranchID       *uint         `gorm:"index" json:"branch_id"`
	ExceptionDate  string        `gorm:"index;not null" json:"exception_date"` // "YYYY-MM-DD"
	Type           ExceptionType `gorm:"not null" json:"type"`
	StartTime      string        `json:"start_time"` // optional "HH:MM"
	EndTime        string        `json:"end_time"`   // optional "HH:MM"
	Reason         string        `json:"reason"`
	CreatedAt      time.Time     `json:"created_at"`
}

type Appointment struct {
	ID                 uint              `gorm:"primaryKey" json:"id"`
	OrganizationID     uint              `gorm:"index;not null" json:"organization_id"`
	BranchID           uint              `gorm:"index;not null" json:"branch_id"`
	DepartmentID       *uint             `gorm:"index" json:"department_id"`
	DoctorID           uint              `gorm:"index;not null" json:"doctor_id"`
	PatientID          uint              `gorm:"index;not null" json:"patient_id"`
	StartAt            time.Time         `gorm:"index;not null" json:"start_at"`
	EndAt              time.Time         `gorm:"index;not null" json:"end_at"`
	Status             AppointmentStatus `gorm:"index;not null" json:"status"`
	Notes              string            `json:"notes"`
	BookedByUserID     uint              `gorm:"not null" json:"booked_by_user_id"`
	IdempotencyKey     *string           `gorm:"uniqueIndex:idx_appt_org_idempotency" json:"idempotency_key,omitempty"`
	IdempotencyHash    string            `gorm:"size:64" json:"-"`
	CancellationReason string            `json:"cancellation_reason"`
	RescheduledFromID  *uint             `json:"rescheduled_from_id"`
	CreatedAt          time.Time         `json:"created_at"`
	UpdatedAt          time.Time         `json:"updated_at"`
	DeletedAt          gorm.DeletedAt    `gorm:"index" json:"-"`

	Branch     Branch      `gorm:"foreignKey:BranchID" json:"branch,omitempty"`
	Department *Department `gorm:"foreignKey:DepartmentID" json:"department,omitempty"`
	Doctor     OrgDoctor   `gorm:"foreignKey:DoctorID" json:"doctor,omitempty"`
	Patient    OrgPatient  `gorm:"foreignKey:PatientID" json:"patient,omitempty"`
	QueueEntry *QueueEntry `gorm:"foreignKey:AppointmentID" json:"queue_entry,omitempty"`
}

type AppointmentHistory struct {
	ID              uint              `gorm:"primaryKey" json:"id"`
	OrganizationID  uint              `gorm:"index;not null" json:"organization_id"`
	AppointmentID   uint              `gorm:"index;not null" json:"appointment_id"`
	FromStatus      AppointmentStatus `json:"from_status"`
	ToStatus        AppointmentStatus `gorm:"not null" json:"to_status"`
	ChangedByUserID uint              `gorm:"not null" json:"changed_by_user_id"`
	Note            string            `json:"note"`
	CreatedAt       time.Time         `json:"created_at"`
}

type QueueEntry struct {
	ID             uint        `gorm:"primaryKey" json:"id"`
	OrganizationID uint        `gorm:"index;not null" json:"organization_id"`
	BranchID       uint        `gorm:"index;not null" json:"branch_id"`
	DoctorID       uint        `gorm:"index;not null" json:"doctor_id"`
	AppointmentID  uint        `gorm:"uniqueIndex;not null" json:"appointment_id"`
	PatientID      uint        `gorm:"index;not null" json:"patient_id"`
	QueueDate      string      `gorm:"index;not null" json:"queue_date"` // "YYYY-MM-DD"
	TokenNumber    int         `gorm:"not null" json:"token_number"`
	Position       int         `gorm:"index;not null" json:"position"`
	Status         QueueStatus `gorm:"index;not null" json:"status"`
	CheckedInAt    time.Time   `json:"checked_in_at"`
	CalledAt       *time.Time  `json:"called_at"`
	StartedAt      *time.Time  `json:"started_at"`
	CompletedAt    *time.Time  `json:"completed_at"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`

	Doctor  OrgDoctor  `gorm:"foreignKey:DoctorID" json:"doctor,omitempty"`
	Patient OrgPatient `gorm:"foreignKey:PatientID" json:"patient,omitempty"`
	Branch  Branch     `gorm:"foreignKey:BranchID" json:"branch,omitempty"`
}

type Notification struct {
	ID             uint       `gorm:"primaryKey" json:"id"`
	OrganizationID uint       `gorm:"index;not null" json:"organization_id"`
	UserID         uint       `gorm:"index;not null" json:"user_id"`
	EventType      string     `gorm:"not null" json:"event_type"`
	Title          string     `gorm:"not null" json:"title"`
	Message        string     `gorm:"not null" json:"message"`
	ReadAt         *time.Time `json:"read_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

type AuditLog struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	OrganizationID *uint     `gorm:"index" json:"organization_id"`
	ActorUserID    uint      `gorm:"index;not null" json:"actor_user_id"`
	Action         string    `gorm:"index;not null" json:"action"`
	EntityType     string    `gorm:"index;not null" json:"entity_type"`
	EntityID       uint      `json:"entity_id"`
	Metadata       string    `gorm:"type:jsonb;default:'{}'" json:"metadata"`
	CreatedAt      time.Time `gorm:"index" json:"created_at"`
}

type OutboxEvent struct {
	ID             uint       `gorm:"primaryKey" json:"id"`
	OrganizationID uint       `gorm:"index;not null" json:"organization_id"`
	UserID         uint       `gorm:"index;not null" json:"user_id"`
	EventType      string     `gorm:"index;not null" json:"event_type"`
	RecipientEmail string     `json:"recipient_email"`
	Title          string     `gorm:"not null" json:"title"`
	Message        string     `gorm:"not null" json:"message"`
	Status         string     `gorm:"default:'pending';index;not null" json:"status"`
	Attempts       int        `gorm:"default:0;not null" json:"attempts"`
	MaxAttempts    int        `gorm:"default:5;not null" json:"max_attempts"`
	NextRetryAt    time.Time  `gorm:"index;not null" json:"next_retry_at"`
	LastError      string     `json:"last_error"`
	DeliveredAt    *time.Time `json:"delivered_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

type SchemaMigration struct {
	Version     string    `gorm:"primaryKey" json:"version"`
	Description string    `gorm:"not null" json:"description"`
	AppliedAt   time.Time `gorm:"not null" json:"applied_at"`
}
