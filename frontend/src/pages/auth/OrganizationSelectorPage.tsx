import { ArrowRight, Building2, MapPin, PlusCircle, Search } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ApiError } from '../../api/client'
import { StatusBadge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { EmptyState } from '../../components/ui/EmptyState'
import { Skeleton } from '../../components/ui/Skeleton'
import { getHomePathForRole, useAuth } from '../../contexts/AuthContext'
import { useToast } from '../../contexts/ToastContext'
import { AuthLayout } from '../../layouts/AuthLayout'
import { authApi } from '../../services/apiServices'
import type { OrganizationMembership } from '../../types'

export function OrganizationSelectorPage() {
  const { user, activeOrgId, switchOrganization, logout } = useAuth()
  const { toast } = useToast()
  const navigate = useNavigate()

  const [orgs, setOrgs] = useState<OrganizationMembership[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [query, setQuery] = useState('')
  const [selectingId, setSelectingId] = useState<number | null>(null)

  const loadOrgs = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await authApi.listMyOrganizations()
      setOrgs(res.organizations || [])
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load your organizations.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    loadOrgs()
  }, [loadOrgs])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return orgs
    return orgs.filter((m) => {
      const name = m.organization?.name || ''
      const slug = m.organization?.slug || ''
      const branch = m.branch?.name || m.organization?.branches?.[0]?.name || ''
      return (
        name.toLowerCase().includes(q) ||
        slug.toLowerCase().includes(q) ||
        branch.toLowerCase().includes(q)
      )
    })
  }, [orgs, query])

  const handleSelect = async (m: OrganizationMembership) => {
    setSelectingId(m.organization_id)
    try {
      await switchOrganization(m.organization_id)
      toast({
        title: `Entered ${m.organization?.name || 'organization'}`,
        variant: 'success',
      })
      navigate(getHomePathForRole(m.role, user?.is_super_admin), { replace: true })
    } catch (err) {
      toast({
        title: 'Unable to select organization',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setSelectingId(null)
    }
  }

  return (
    <AuthLayout
      title="Select your healthcare organization"
      subtitle="Choose the hospital or clinic you want to access."
    >
      <div className="space-y-4">
        <div className="relative">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-muted)]" />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search hospitals or clinics..."
            aria-label="Search your organizations"
            className="h-9 w-full rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] pl-9 pr-3 text-sm text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:border-[var(--accent-primary)] focus:outline-none"
          />
        </div>

        {loading ? (
          <div className="space-y-2.5">
            <Skeleton className="h-16 w-full rounded-xl" />
            <Skeleton className="h-16 w-full rounded-xl" />
          </div>
        ) : error ? (
          <div className="rounded-lg border border-rose-200 bg-rose-50 p-4 text-center text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
            <p>{error}</p>
            <Button size="sm" variant="secondary" onClick={loadOrgs} className="mt-2">
              Retry
            </Button>
          </div>
        ) : filtered.length === 0 ? (
          <EmptyState
            icon={<Building2 className="h-5 w-5" />}
            title="No matching organizations"
            description="No active healthcare organizations match your search."
          />
        ) : (
          <div className="max-h-80 space-y-2.5 overflow-y-auto pr-1">
            {filtered.map((m) => {
              const org = m.organization
              const branchLabel =
                m.branch?.name ||
                (org?.branches && org.branches.length > 0
                  ? `${org.branches.length} branch(es)`
                  : org?.timezone || 'Main Branch')
              const isSelected = activeOrgId === m.organization_id
              return (
                <div
                  key={m.id}
                  className={`flex items-center justify-between gap-3 rounded-xl border p-3.5 transition-colors ${
                    isSelected
                      ? 'border-[var(--accent-primary)] bg-[var(--accent-soft)]/40'
                      : 'border-[var(--border-default)] bg-[var(--bg-canvas)] hover:border-[var(--border-strong)]'
                  }`}
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-[var(--accent-soft)] text-[var(--accent-text)]">
                      <Building2 className="h-4 w-4" />
                    </div>
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <p className="truncate text-sm font-semibold text-[var(--text-primary)]">
                          {org?.name || `Organization #${m.organization_id}`}
                        </p>
                        <StatusBadge status={m.status} />
                      </div>
                      <p className="mt-0.5 flex items-center gap-1 truncate text-xs text-[var(--text-secondary)]">
                        <MapPin className="h-3 w-3 shrink-0" />
                        <span>{branchLabel}</span>
                        <span>·</span>
                        <span className="capitalize">{m.role.replace(/_/g, ' ')}</span>
                      </p>
                    </div>
                  </div>
                  <Button
                    size="sm"
                    loading={selectingId === m.organization_id}
                    onClick={() => handleSelect(m)}
                  >
                    <span>Select</span>
                    <ArrowRight className="h-3.5 w-3.5" />
                  </Button>
                </div>
              )
            })}
          </div>
        )}

        <div className="flex items-center justify-between border-t border-[var(--border-default)] pt-3 text-xs">
          <Link
            to="/no-organization"
            className="inline-flex items-center gap-1 font-medium text-[var(--accent-text)] hover:underline"
          >
            <PlusCircle className="h-3.5 w-3.5" />
            Join another clinic
          </Link>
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
