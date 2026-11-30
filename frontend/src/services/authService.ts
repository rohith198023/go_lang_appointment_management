import { apiRequest } from '../api/client'

export interface PatientSignupPayload {
  name: string
  email: string
  password: string
  phone: string
}

export interface DoctorSignupPayload {
  name: string
  email: string
  password: string
  specialization: string
  avg_consult_min: number
}

export interface LoginPayload {
  email: string
  password: string
}

export interface VerifyOtpPayload {
  email: string
  otp: string
}

export const authService = {
  patientSignup: (payload: PatientSignupPayload) =>
    apiRequest<{ message: string }>('/auth/patient/signup', {
      method: 'POST',
      body: payload,
      skipAuth: true,
    }),

  patientLogin: (payload: LoginPayload) =>
    apiRequest<{ message: string }>('/auth/patient/login', {
      method: 'POST',
      body: payload,
      skipAuth: true,
    }),

  verifyPatientOtp: (payload: VerifyOtpPayload) =>
    apiRequest<{ message: string; token: string }>('/auth/verify-otp/patient', {
      method: 'POST',
      body: payload,
      skipAuth: true,
    }),

  doctorSignup: (payload: DoctorSignupPayload) =>
    apiRequest<{ message: string }>('/auth/doctor/signup', {
      method: 'POST',
      body: payload,
      skipAuth: true,
    }),

  doctorLogin: (payload: LoginPayload) =>
    apiRequest<{ message: string }>('/auth/doctor/login', {
      method: 'POST',
      body: payload,
      skipAuth: true,
    }),

  verifyDoctorOtp: (payload: VerifyOtpPayload) =>
    apiRequest<{ message: string; token: string }>('/auth/verify-otp/doctor', {
      method: 'POST',
      body: payload,
      skipAuth: true,
    }),

  adminLogin: (payload: LoginPayload) =>
    apiRequest<{ message: string; token: string }>('/auth/admin/login', {
      method: 'POST',
      body: payload,
      skipAuth: true,
    }),
}
