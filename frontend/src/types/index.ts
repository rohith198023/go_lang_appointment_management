export type OrgRole =
  | 'super_admin'
  | 'org_owner'
  | 'org_admin'
  | 'receptionist'
  | 'doctor'
  | 'patient'

export type OrgStatus = 'active' | 'suspended'

export interface User {
  id: number
  name: string
  email: string
  phone: string
  is_super_admin: boolean
  status: string
  created_at: string
}

export interface Branch {
  id: number
  organization_id: number
  name: string
  address: string
  phone: string
  timezone: string
  is_active: boolean
}

export interface Department {
  id: number
  organization_id: number
  name: string
  description: string
}

export interface Organization {
  id: number
  name: string
  slug: string
  status: OrgStatus
  timezone: string
  booking_cutoff_minutes: number
  cancel_cutoff_minutes: number
  auto_confirm_appointments: boolean
  default_slot_minutes: number
  created_at: string
  branches?: Branch[]
  departments?: Department[]
}

export interface OrganizationMembership {
  id: number
  organization_id: number
  user_id: number
  role: OrgRole
  branch_id?: number | null
  status: string
  organization?: Organization
  user?: User
  branch?: Branch | null
}

export interface OrgDoctor {
  id: number
  organization_id: number
  user_id: number
  department_id?: number | null
  specialization: string
  avg_consult_minutes: number
  bio?: string
  is_active: boolean
  user?: User
  department?: Department | null
  branches?: Branch[]
}

export interface OrgPatient {
  id: number
  organization_id: number
  user_id?: number | null
  name: string
  email: string
  phone: string
  date_of_birth?: string
  gender?: string
  status: string
  created_at: string
}

export interface ScheduleBreak {
  id: number
  schedule_id: number
  start_time: string
  end_time: string
  label: string
}

export interface DoctorSchedule {
  id: number
  organization_id: number
  doctor_id: number
  branch_id: number
  day_of_week: number
  start_time: string
  end_time: string
  slot_duration_minutes: number
  is_active: boolean
  branch?: Branch
  breaks?: ScheduleBreak[]
}

export interface ScheduleException {
  id: number
  organization_id: number
  doctor_id: number
  branch_id?: number | null
  exception_date: string
  type: 'leave' | 'holiday' | 'custom_hours' | 'blocked'
  start_time: string
  end_time: string
  reason: string
}

export interface TimeSlot {
  start_at: string
  end_at: string
  label: string
}

export interface QueueEntry {
  id: number
  organization_id: number
  branch_id: number
  doctor_id: number
  appointment_id: number
  patient_id: number
  queue_date: string
  token_number: number
  position: number
  status: 'waiting' | 'called' | 'in_consultation' | 'completed' | 'skipped' | 'no_show' | 'cancelled'
  checked_in_at: string
  called_at?: string | null
  started_at?: string | null
  completed_at?: string | null
  doctor?: OrgDoctor
  patient?: OrgPatient
  branch?: Branch
}

export interface Appointment {
  id: number
  organization_id: number
  branch_id: number
  department_id?: number | null
  doctor_id: number
  patient_id: number
  start_at: string
  end_at: string
  status: string
  notes?: string
  cancellation_reason?: string
  created_at: string
  branch?: Branch
  department?: Department | null
  doctor?: OrgDoctor
  patient?: OrgPatient
  queue_entry?: QueueEntry | null
}

export interface AppointmentHistory {
  id: number
  appointment_id: number
  from_status: string
  to_status: string
  changed_by_user_id: number
  note: string
  created_at: string
}

export interface NotificationItem {
  id: number
  organization_id: number
  user_id: number
  event_type: string
  title: string
  message: string
  read_at?: string | null
  created_at: string
}

export interface AuditLog {
  id: number
  organization_id?: number | null
  actor_user_id: number
  action: string
  entity_type: string
  entity_id: number
  metadata: string
  created_at: string
}

export interface PlatformOverview {
  total_organizations: number
  active_organizations: number
  suspended_organizations: number
  total_users: number
  total_appointments: number
}
