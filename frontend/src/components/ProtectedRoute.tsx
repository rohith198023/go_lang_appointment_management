import { Navigate, Outlet } from 'react-router-dom'
import { Skeleton } from '../components/ui/Skeleton'
import { getHomePathForRole, useAuth } from '../contexts/AuthContext'
import type { OrgRole } from '../types'

export function ProtectedRoute({
  allowedRoles,
  requireSuperAdmin = false,
}: {
  allowedRoles?: OrgRole[]
  requireSuperAdmin?: boolean
}) {
  const { isAuthenticated, user, memberships, activeOrgId, effectiveRole, loading } = useAuth()

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg-canvas)] p-6">
        <div className="w-full max-w-md space-y-3">
          <Skeleton className="h-8 w-48" />
          <Skeleton className="h-32 w-full" />
        </div>
      </div>
    )
  }

  if (!isAuthenticated || !user) {
    return <Navigate to="/login" replace />
  }

  if (requireSuperAdmin && !user.is_super_admin) {
    return <Navigate to={getHomePathForRole(effectiveRole, user.is_super_admin)} replace />
  }

  if (!requireSuperAdmin && allowedRoles && allowedRoles.length > 0) {
    if (memberships.length === 0 && !user.is_super_admin) {
      return <Navigate to="/no-organization" replace />
    }
    if (memberships.length > 1 && !activeOrgId && !user.is_super_admin) {
      return <Navigate to="/select-organization" replace />
    }
    const hasAccess = effectiveRole && allowedRoles.includes(effectiveRole)
    if (!hasAccess) {
      return <Navigate to={getHomePathForRole(effectiveRole, user.is_super_admin)} replace />
    }
  }

  return <Outlet />
}

export function ProtectedPatientRoute() {
  return <ProtectedRoute allowedRoles={['patient']} />
}

export function PublicOnlyRoute() {
  const { isAuthenticated, user, memberships, activeOrgId, effectiveRole, loading } = useAuth()

  if (loading) {
    return null
  }

  if (isAuthenticated && user) {
    if (memberships.length === 0 && !user.is_super_admin) {
      return <Navigate to="/no-organization" replace />
    }
    if (memberships.length > 1 && !activeOrgId && !user.is_super_admin) {
      return <Navigate to="/select-organization" replace />
    }
    return <Navigate to={getHomePathForRole(effectiveRole, user.is_super_admin)} replace />
  }

  return <Outlet />
}
