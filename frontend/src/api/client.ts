export class ApiError extends Error {
  status: number
  details?: string

  constructor(message: string, status: number, details?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.details = details
  }
}

const TOKEN_STORAGE_KEY = 'carequeue_auth_token'
const ORG_STORAGE_KEY = 'carequeue_active_org_id'

export function getStoredToken(): string | null {
  return localStorage.getItem(TOKEN_STORAGE_KEY)
}

export function setStoredToken(token: string): void {
  localStorage.setItem(TOKEN_STORAGE_KEY, token)
}

export function clearStoredToken(): void {
  localStorage.removeItem(TOKEN_STORAGE_KEY)
}

export function getStoredOrgId(): number | null {
  const raw = localStorage.getItem(ORG_STORAGE_KEY)
  if (!raw) return null
  const num = Number(raw)
  return Number.isFinite(num) && num > 0 ? num : null
}

export function setStoredOrgId(orgId: number | null): void {
  if (orgId && orgId > 0) {
    localStorage.setItem(ORG_STORAGE_KEY, String(orgId))
  } else {
    localStorage.removeItem(ORG_STORAGE_KEY)
  }
}

type UnauthorizedHandler = () => void
let onUnauthorized: UnauthorizedHandler | null = null

export function registerUnauthorizedHandler(handler: UnauthorizedHandler): void {
  onUnauthorized = handler
}

function extractErrorMessage(data: unknown, fallback: string): { message: string; details?: string } {
  if (!data || typeof data !== 'object') {
    return { message: fallback }
  }
  const record = data as Record<string, unknown>
  const message =
    (typeof record.error === 'string' && record.error) ||
    (typeof record.Error === 'string' && record.Error) ||
    (typeof record.message === 'string' && record.message) ||
    (typeof record.Message === 'string' && record.Message) ||
    fallback
  const details = typeof record.details === 'string' ? record.details : undefined
  return { message, details }
}

interface RequestOptions extends Omit<RequestInit, 'body'> {
  body?: unknown
  skipAuth?: boolean
  orgId?: number | null
}

const rawApiBase =
  (import.meta.env.VITE_API_BASE_URL as string | undefined)?.trim().replace(/\/+$/, '') || ''
const API_BASE =
  rawApiBase && !/^https?:\/\//i.test(rawApiBase) ? `https://${rawApiBase}` : rawApiBase

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { body, skipAuth = false, orgId, headers: customHeaders, ...rest } = options
  const headers = new Headers(customHeaders)

  if (body !== undefined && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  if (!skipAuth) {
    const token = getStoredToken()
    if (token) {
      headers.set('Authorization', `Bearer ${token}`)
    }
    const resolvedOrg = orgId !== undefined ? orgId : getStoredOrgId()
    if (resolvedOrg && resolvedOrg > 0 && !headers.has('X-Organization-ID')) {
      headers.set('X-Organization-ID', String(resolvedOrg))
    }
  }

  let response: Response
  try {
    response = await fetch(`${API_BASE}${path}`, {
      ...rest,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw new ApiError('Unable to reach server. Please check your connection.', 0)
  }

  const contentType = response.headers.get('content-type') || ''
  let parsed: unknown = null
  if (contentType.includes('application/json')) {
    try {
      parsed = await response.json()
    } catch {
      parsed = null
    }
  }

  if (!response.ok) {
    if (response.status === 401 && !skipAuth && onUnauthorized) {
      onUnauthorized()
    }
    const { message, details } = extractErrorMessage(
      parsed,
      `Request failed with status ${response.status}`,
    )
    throw new ApiError(message, response.status, details)
  }

  return parsed as T
}
