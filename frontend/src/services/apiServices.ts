import { apiRequest } from '../api/client'
import type {
  Appointment,
  AppointmentHistory,
  AuditLog,
  Branch,
  Department,
  DoctorSchedule,
  NotificationItem,
  Organization,
  OrganizationMembership,
  OrgDoctor,
  OrgPatient,
  OrgRole,
  OrgStatus,
  PlatformOverview,
  QueueEntry,
  ScheduleException,
  TimeSlot,
  User,
} from '../types'

export interface AuthSessionResponse {
  message: string
  token: string
  user: User
  active_org_id: number | null
  memberships: OrganizationMembership[]
}

export const authApi = {
  register: (payload: {
    name: string
    email: string
    phone?: string
    password: string
    confirm_password?: string
    organization_id?: number
  }) =>
    apiRequest<{ message: string; user: User }>('/api/v1/auth/register', {
      method: 'POST',
      body: payload,
      skipAuth: true,
    }),

  login: (payload: { email: string; password: string }) =>
    apiRequest<AuthSessionResponse>('/api/v1/auth/login', {
      method: 'POST',
      body: payload,
      skipAuth: true,
    }),

  requestOtp: (email: string) =>
    apiRequest<{ message: string }>('/api/v1/auth/otp/request', {
      method: 'POST',
      body: { email },
      skipAuth: true,
    }),

  verifyOtp: (email: string, otp: string) =>
    apiRequest<AuthSessionResponse>('/api/v1/auth/otp/verify', {
      method: 'POST',
      body: { email, otp },
      skipAuth: true,
    }),

  me: () =>
    apiRequest<{
      user: User
      active_org_id: number | null
      memberships: OrganizationMembership[]
    }>('/api/v1/auth/me'),

  listMyOrganizations: () =>
    apiRequest<{ organizations: OrganizationMembership[]; active_org_id: number | null }>(
      '/api/v1/auth/organizations',
    ),

  selectOrganization: (organizationId: number) =>
    apiRequest<AuthSessionResponse>('/api/v1/auth/select-organization', {
      method: 'POST',
      body: { organization_id: organizationId },
    }),

  switchOrganization: (organizationId: number) =>
    apiRequest<AuthSessionResponse>('/api/v1/auth/switch-organization', {
      method: 'POST',
      body: { organization_id: organizationId },
    }),

  logout: () =>
    apiRequest<{ message: string }>('/api/v1/auth/logout', { method: 'POST' }),

  updateProfile: (payload: { name?: string; phone?: string }) =>
    apiRequest<{ message: string; user: User }>('/api/v1/auth/profile', {
      method: 'PUT',
      body: payload,
    }),

  joinOrganizationAsPatient: (organizationId: number) =>
    apiRequest<{ message: string; membership: OrganizationMembership }>('/api/v1/org/join-patient', {
      method: 'POST',
      body: { organization_id: organizationId },
    }),
}

export const platformApi = {
  registerOrganization: (payload: {
    organization_name: string
    slug?: string
    timezone?: string
    branch_name?: string
    branch_address?: string
    owner_name: string
    owner_email: string
    owner_password: string
  }) =>
    apiRequest<{ message: string; organization: Organization; branch: Branch; owner: User }>(
      '/api/v1/organizations/register',
      { method: 'POST', body: payload, skipAuth: true },
    ),

  overview: () => apiRequest<PlatformOverview>('/api/v1/platform/overview'),

  listOrganizations: () =>
    apiRequest<{ organizations: Organization[] }>('/api/v1/platform/organizations'),

  updateOrganizationStatus: (orgId: number, status: OrgStatus) =>
    apiRequest<{ message: string; organization: Organization }>(
      `/api/v1/platform/organizations/${orgId}/status`,
      { method: 'PATCH', body: { status } },
    ),
}

export const orgApi = {
  getSettings: () => apiRequest<{ organization: Organization }>('/api/v1/org/settings'),

  updateSettings: (payload: Partial<Organization>) =>
    apiRequest<{ message: string; organization: Organization }>('/api/v1/org/settings', {
      method: 'PUT',
      body: payload,
    }),

  listBranches: () => apiRequest<{ branches: Branch[] }>('/api/v1/org/branches'),

  createBranch: (payload: { name: string; address?: string; phone?: string; timezone?: string }) =>
    apiRequest<{ branch: Branch }>('/api/v1/org/branches', { method: 'POST', body: payload }),

  updateBranch: (branchId: number, payload: Partial<Branch>) =>
    apiRequest<{ branch: Branch }>(`/api/v1/org/branches/${branchId}`, {
      method: 'PUT',
      body: payload,
    }),

  listDepartments: () => apiRequest<{ departments: Department[] }>('/api/v1/org/departments'),

  createDepartment: (payload: { name: string; description?: string }) =>
    apiRequest<{ department: Department }>('/api/v1/org/departments', {
      method: 'POST',
      body: payload,
    }),

  listMembers: () => apiRequest<{ members: OrganizationMembership[] }>('/api/v1/org/members'),

  addMember: (payload: {
    name?: string
    email: string
    phone?: string
    password?: string
    role: OrgRole
    branch_id?: number
    department_id?: number
    specialization?: string
    avg_consult_minutes?: number
  }) => apiRequest<{ member: OrganizationMembership }>('/api/v1/org/members', { method: 'POST', body: payload }),

  updateMember: (memberId: number, payload: { role?: OrgRole; status?: string; branch_id?: number }) =>
    apiRequest<{ member: OrganizationMembership }>(`/api/v1/org/members/${memberId}`, {
      method: 'PATCH',
      body: payload,
    }),

  listAuditLogs: () => apiRequest<{ audit_logs: AuditLog[] }>('/api/v1/org/audit-logs'),
}

export const clinicalApi = {
  listPublicOrganizations: () =>
    apiRequest<{ organizations: Organization[] }>('/api/v1/public/organizations', { skipAuth: true }),

  listPublicOrgDoctors: (orgId: number, branchId?: number) => {
    const qs = branchId ? `?branch_id=${branchId}` : ''
    return apiRequest<{ doctors: OrgDoctor[]; organization: Organization }>(
      `/api/v1/public/organizations/${orgId}/doctors${qs}`,
      { skipAuth: true },
    )
  },

  getAvailableSlots: (orgId: number, doctorId: number, branchId: number, date: string) =>
    apiRequest<{ slots: TimeSlot[]; reason?: string; date: string }>(
      `/api/v1/public/organizations/${orgId}/doctors/${doctorId}/slots?branch_id=${branchId}&date=${date}`,
      { skipAuth: true },
    ),

  listDoctors: () => apiRequest<{ doctors: OrgDoctor[] }>('/api/v1/org/doctors'),

  listDoctorSchedules: (doctorId: number) =>
    apiRequest<{ schedules: DoctorSchedule[] }>(`/api/v1/org/doctors/${doctorId}/schedules`),

  createDoctorSchedule: (
    doctorId: number,
    payload: {
      branch_id: number
      day_of_week: number
      start_time: string
      end_time: string
      slot_duration_minutes: number
      breaks?: { start_time: string; end_time: string; label?: string }[]
    },
  ) =>
    apiRequest<{ schedule: DoctorSchedule }>(`/api/v1/org/doctors/${doctorId}/schedules`, {
      method: 'POST',
      body: payload,
    }),

  updateDoctorSchedule: (
    scheduleId: number,
    payload: {
      branch_id: number
      day_of_week: number
      start_time: string
      end_time: string
      slot_duration_minutes: number
      breaks?: { start_time: string; end_time: string; label?: string }[]
    },
  ) =>
    apiRequest<{ schedule: DoctorSchedule }>(`/api/v1/org/schedules/${scheduleId}`, {
      method: 'PUT',
      body: payload,
    }),

  deleteSchedule: (scheduleId: number) =>
    apiRequest<{ message: string }>(`/api/v1/org/schedules/${scheduleId}`, { method: 'DELETE' }),

  listExceptions: (doctorId: number) =>
    apiRequest<{ exceptions: ScheduleException[] }>(`/api/v1/org/doctors/${doctorId}/exceptions`),

  createException: (
    doctorId: number,
    payload: {
      branch_id?: number
      exception_date: string
      type: 'leave' | 'holiday' | 'custom_hours' | 'blocked'
      start_time?: string
      end_time?: string
      reason?: string
    },
  ) =>
    apiRequest<{ exception: ScheduleException }>(`/api/v1/org/doctors/${doctorId}/exceptions`, {
      method: 'POST',
      body: payload,
    }),

  listPatients: () => apiRequest<{ patients: OrgPatient[] }>('/api/v1/org/patients'),

  createPatient: (payload: {
    name: string
    email?: string
    phone?: string
    date_of_birth?: string
    gender?: string
  }) => apiRequest<{ patient: OrgPatient }>('/api/v1/org/patients', { method: 'POST', body: payload }),

  listAppointments: () => apiRequest<{ appointments: Appointment[] }>('/api/v1/org/appointments'),

  bookAppointment: (
    payload: {
      branch_id: number
      department_id?: number
      doctor_id: number
      patient_id?: number
      start_at: string
      notes?: string
    },
    idempotencyKey?: string,
  ) =>
    apiRequest<{ message: string; appointment: Appointment }>('/api/v1/org/appointments', {
      method: 'POST',
      body: payload,
      headers: idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : undefined,
    }),

  transitionAppointment: (appointmentId: number, status: string, note?: string) =>
    apiRequest<{ message: string; appointment: Appointment }>(
      `/api/v1/org/appointments/${appointmentId}/transition`,
      { method: 'POST', body: { status, note } },
    ),

  rescheduleAppointment: (appointmentId: number, startAt: string) =>
    apiRequest<{ message: string; appointment: Appointment }>(
      `/api/v1/org/appointments/${appointmentId}/reschedule`,
      { method: 'POST', body: { start_at: startAt } },
    ),

  getAppointmentHistory: (appointmentId: number) =>
    apiRequest<{ history: AppointmentHistory[] }>(
      `/api/v1/org/appointments/${appointmentId}/history`,
    ),

  checkIn: (appointmentId: number) =>
    apiRequest<{ message: string; queue_entry: QueueEntry }>(
      `/api/v1/org/appointments/${appointmentId}/check-in`,
      { method: 'POST' },
    ),

  listQueues: (params?: { doctor_id?: number; branch_id?: number; queue_date?: string }) => {
    const qs = new URLSearchParams()
    if (params?.doctor_id) qs.set('doctor_id', String(params.doctor_id))
    if (params?.branch_id) qs.set('branch_id', String(params.branch_id))
    if (params?.queue_date) qs.set('queue_date', params.queue_date)
    const suffix = qs.toString() ? `?${qs.toString()}` : ''
    return apiRequest<{ queues: QueueEntry[] }>(`/api/v1/org/queues${suffix}`)
  },

  callNext: (doctorId: number, branchId: number) =>
    apiRequest<{ message: string; queue_entry: QueueEntry }>('/api/v1/org/queues/call-next', {
      method: 'POST',
      body: { doctor_id: doctorId, branch_id: branchId },
    }),

  startQueue: (queueId: number) =>
    apiRequest<{ message: string; queue_entry: QueueEntry }>(`/api/v1/org/queues/${queueId}/start`, {
      method: 'POST',
    }),

  completeQueue: (queueId: number) =>
    apiRequest<{ message: string; queue_entry: QueueEntry }>(`/api/v1/org/queues/${queueId}/complete`, {
      method: 'POST',
    }),

  skipQueue: (queueId: number) =>
    apiRequest<{ message: string; queue_entry: QueueEntry }>(`/api/v1/org/queues/${queueId}/skip`, {
      method: 'POST',
    }),

  noShowQueue: (queueId: number) =>
    apiRequest<{ message: string; queue_entry: QueueEntry }>(`/api/v1/org/queues/${queueId}/no-show`, {
      method: 'POST',
    }),

  listNotifications: () =>
    apiRequest<{ notifications: NotificationItem[] }>('/api/v1/org/notifications'),

  markNotificationRead: (notificationId: number) =>
    apiRequest<{ message: string }>(`/api/v1/org/notifications/${notificationId}/read`, {
      method: 'PATCH',
    }),
}
