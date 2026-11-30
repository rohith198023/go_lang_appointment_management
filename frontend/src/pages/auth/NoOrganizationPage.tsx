import { Building2, MapPin, Search } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ApiError } from '../../api/client'
import { Button } from '../../components/ui/Button'
import { EmptyState } from '../../components/ui/EmptyState'
import { Skeleton } from '../../components/ui/Skeleton'
import { useAuth } from '../../contexts/AuthContext'
import { useToast } from '../../contexts/ToastContext'
import { AuthLayout } from '../../layouts/AuthLayout'
import { authApi, clinicalApi } from '../../services/apiServices'
import type { Organization } from '../../types'

export function NoOrganizationPage() {
  const { memberships, refreshSession, switchOrganization, logout } = useAuth()
  const { toast } = useToast()
  const navigate = useNavigate()

  const [orgs, setOrgs] = useState<Organization[]>([])
  const [loading, setLoading] = useState(true)
  const [query, setQuery] = useState('')
  const [joiningId, setJoiningId] = useState<number | null>(null)

  const loadPublicOrgs = useCallback(async () => {
    setLoading(true)
    try {
      const res = await clinicalApi.listPublicOrganizations()
      setOrgs(res.organizations || [])
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    loadPublicOrgs()
  }, [loadPublicOrgs])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    const memberSet = new Set(memberships.map((m) => m.organization_id))
    return orgs.filter((o) => {
      if (memberSet.has(o.id)) return false
      if (!q) return true
      return o.name.toLowerCase().includes(q) || o.slug.toLowerCase().includes(q)
    })
  }, [orgs, memberships, query])

  const handleJoin = async (org: Organization) => {
    setJoiningId(org.id)
    try {
      await authApi.joinOrganizationAsPatient(org.id)
      await refreshSession()
      await switchOrganization(org.id)
      toast({ title: `Joined ${org.name}`, variant: 'success' })
      navigate('/patient', { replace: true })
    } catch (err) {
      toast({
        title: 'Unable to join organization',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setJoiningId(null)
    }
  }

  return (
    <AuthLayout
      title="Join a healthcare organization"
      subtitle={
        memberships.length === 0
          ? 'Your account is not linked to any hospital or clinic yet.'
          : 'Enroll as a patient at another hospital or clinic.'
      }
    >
      <div className="space-y-4">
        <div className="relative">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-muted)]" />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search active hospitals & clinics..."
            aria-label="Search organizations to join"
            className="h-9 w-full rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] pl-9 pr-3 text-sm text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:border-[var(--accent-primary)] focus:outline-none"
          />
        </div>

        {loading ? (
          <div className="space-y-2.5">
            <Skeleton className="h-14 w-full rounded-xl" />
            <Skeleton className="h-14 w-full rounded-xl" />
          </div>
        ) : filtered.length === 0 ? (
          <EmptyState
            icon={<Building2 className="h-5 w-5" />}
            title="No available organizations"
            description="No additional active organizations are available to join right now."
          />
        ) : (
          <div className="max-h-72 space-y-2.5 overflow-y-auto pr-1">
            {filtered.map((o) => (
              <div
                key={o.id}
                className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-default)] bg-[var(--bg-canvas)] p-3.5"
              >
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold text-[var(--text-primary)]">{o.name}</p>
                  <p className="mt-0.5 flex items-center gap-1 text-xs text-[var(--text-secondary)]">
                    <MapPin className="h-3 w-3 shrink-0" />
                    <span>{o.branches?.length ? `${o.branches.length} branch(es)` : o.timezone}</span>
                  </p>
                </div>
                <Button size="sm" loading={joiningId === o.id} onClick={() => handleJoin(o)}>
                  Join
                </Button>
              </div>
            ))}
          </div>
        )}

        <div className="flex items-center justify-between border-t border-[var(--border-default)] pt-3 text-xs">
          {memberships.length > 0 ? (
            <button
              type="button"
              onClick={() => navigate('/select-organization')}
              className="font-medium text-[var(--accent-text)] hover:underline"
            >
              Back to my organizations
            </button>
          ) : (
            <span />
          )}
          <button
            type="button"
            onClick={async () => {
              await logout()
              navigate('/login', { replace: true })
            }}
            className="text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            Sign out
          </button>
        </div>
      </div>
    </AuthLayout>
  )
}
