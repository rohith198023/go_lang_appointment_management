import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import {
  clearStoredToken,
  getStoredOrgId,
  getStoredToken,
  registerUnauthorizedHandler,
  setStoredOrgId,
  setStoredToken,
} from '../api/client'
import { authApi, type AuthSessionResponse } from '../services/apiServices'
import type { OrganizationMembership, OrgRole, User } from '../types'

interface AuthContextValue {
  user: User | null
  memberships: OrganizationMembership[]
  activeOrgId: number | null
  activeMembership: OrganizationMembership | null
  effectiveRole: OrgRole | null
  loading: boolean
  isAuthenticated: boolean
  applySession: (res: AuthSessionResponse) => void
  switchOrganization: (orgId: number) => Promise<void>
  refreshSession: () => Promise<void>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function getHomePathForRole(role: OrgRole | null, isSuperAdmin?: boolean): string {
  if (isSuperAdmin && !role) return '/platform'
  switch (role) {
    case 'super_admin':
      return '/platform'
    case 'org_owner':
    case 'org_admin':
      return '/org'
    case 'receptionist':
      return '/desk'
    case 'doctor':
      return '/doctor'
    case 'patient':
      return '/patient'
    default:
      return isSuperAdmin ? '/platform' : '/no-organization'
  }
}

export function getPostLoginPath(res: AuthSessionResponse): string {
  const activeMemberships = res.memberships || []
  if (res.user.is_super_admin && activeMemberships.length === 0) {
    return '/platform'
  }
  if (activeMemberships.length === 0) {
    return '/no-organization'
  }
  if (activeMemberships.length > 1 && !res.active_org_id) {
    return '/select-organization'
  }
  const matched = activeMemberships.find((m) => m.organization_id === res.active_org_id) || activeMemberships[0]
  return getHomePathForRole(matched?.role || null, res.user.is_super_admin)
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [memberships, setMemberships] = useState<OrganizationMembership[]>([])
  const [activeOrgId, setActiveOrgId] = useState<number | null>(() => getStoredOrgId())
  const [loading, setLoading] = useState<boolean>(() => Boolean(getStoredToken()))

  const clearLocalSession = useCallback(() => {
    clearStoredToken()
    setStoredOrgId(null)
    setUser(null)
    setMemberships([])
    setActiveOrgId(null)
  }, [])

  const applySession = useCallback((res: AuthSessionResponse) => {
    setStoredToken(res.token)
    const activeList = res.memberships || []
    let nextOrgId: number | null = res.active_org_id ?? null
    if (!nextOrgId && activeList.length === 1) {
      nextOrgId = activeList[0].organization_id
    }
    setStoredOrgId(nextOrgId)
    setUser(res.user)
    setMemberships(activeList)
    setActiveOrgId(nextOrgId)
  }, [])

  const refreshSession = useCallback(async () => {
    const token = getStoredToken()
    if (!token) {
      setLoading(false)
      return
    }
    try {
      const me = await authApi.me()
      const activeList = me.memberships || []
      setUser(me.user)
      setMemberships(activeList)

      const storedOrg = getStoredOrgId()
      const validStored = storedOrg && activeList.some((m) => m.organization_id === storedOrg) ? storedOrg : null
      let resolvedOrg: number | null = me.active_org_id ?? validStored
      if (!resolvedOrg && activeList.length === 1) {
        resolvedOrg = activeList[0].organization_id
      }
      setStoredOrgId(resolvedOrg)
      setActiveOrgId(resolvedOrg)
    } catch {
      clearLocalSession()
    } finally {
      setLoading(false)
    }
  }, [clearLocalSession])

  useEffect(() => {
    registerUnauthorizedHandler(clearLocalSession)
    refreshSession()
  }, [clearLocalSession, refreshSession])

  const switchOrganization = useCallback(
    async (orgId: number) => {
      const res = await authApi.switchOrganization(orgId)
      applySession(res)
    },
    [applySession],
  )

  const logout = useCallback(async () => {
    try {
      if (getStoredToken()) {
        await authApi.logout()
      }
    } catch {
      // Ignore network errors on logout
    } finally {
      clearLocalSession()
    }
  }, [clearLocalSession])

  const activeMembership = useMemo(() => {
    if (!activeOrgId) return null
    return memberships.find((m) => m.organization_id === activeOrgId) || null
  }, [memberships, activeOrgId])

  const effectiveRole: OrgRole | null = useMemo(() => {
    if (activeMembership) return activeMembership.role
    if (user?.is_super_admin) return 'super_admin'
    return null
  }, [activeMembership, user])

  const value = useMemo(
    () => ({
      user,
      memberships,
      activeOrgId: activeMembership?.organization_id ?? activeOrgId,
      activeMembership,
      effectiveRole,
      loading,
      isAuthenticated: Boolean(user),
      applySession,
      switchOrganization,
      refreshSession,
      logout,
    }),
    [
      user,
      memberships,
      activeOrgId,
      activeMembership,
      effectiveRole,
      loading,
      applySession,
      switchOrganization,
      refreshSession,
      logout,
    ],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
