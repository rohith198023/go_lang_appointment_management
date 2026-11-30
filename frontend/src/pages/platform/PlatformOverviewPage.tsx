import { Building2, RefreshCw } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { ApiError } from '../../api/client'
import { StatusBadge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Card } from '../../components/ui/Card'
import { DataTable, type Column } from '../../components/ui/DataTable'
import { ConfirmDialog } from '../../components/ui/Modal'
import { Skeleton } from '../../components/ui/Skeleton'
import { useToast } from '../../contexts/ToastContext'
import { platformApi } from '../../services/apiServices'
import type { Organization, PlatformOverview } from '../../types'
import { formatDateTime } from '../../utils/format'

export function PlatformOverviewPage() {
  const { toast } = useToast()
  const [overview, setOverview] = useState<PlatformOverview | null>(null)
  const [orgs, setOrgs] = useState<Organization[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [toggleTarget, setToggleTarget] = useState<Organization | null>(null)
  const [updating, setUpdating] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [ov, orgRes] = await Promise.all([
        platformApi.overview(),
        platformApi.listOrganizations(),
      ])
      setOverview(ov)
      setOrgs(orgRes.organizations || [])
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load platform data.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const handleToggleStatus = async () => {
    if (!toggleTarget) return
    const nextStatus = toggleTarget.status === 'active' ? 'suspended' : 'active'
    setUpdating(true)
    try {
      await platformApi.updateOrganizationStatus(toggleTarget.id, nextStatus)
      toast({ title: `Organization ${nextStatus}`, variant: 'success' })
      setToggleTarget(null)
      await load()
    } catch (err) {
      toast({
        title: 'Failed to update status',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setUpdating(false)
    }
  }

  const columns: Column<Organization>[] = [
    {
      key: 'id',
      header: 'ID',
      render: (o) => <span className="font-mono-tabular text-xs">#{o.id}</span>,
    },
    {
      key: 'name',
      header: 'Organization',
      render: (o) => (
        <div>
          <p className="font-medium text-[var(--text-primary)]">{o.name}</p>
          <p className="font-mono-tabular text-xs text-[var(--text-muted)]">{o.slug}</p>
        </div>
      ),
    },
    {
      key: 'tz',
      header: 'Timezone',
      render: (o) => <span className="text-xs text-[var(--text-secondary)]">{o.timezone}</span>,
    },
    {
      key: 'branches',
      header: 'Branches',
      render: (o) => <span className="tabular-nums text-xs">{o.branches?.length ?? 0}</span>,
    },
    {
      key: 'status',
      header: 'Status',
      render: (o) => <StatusBadge status={o.status} />,
    },
    {
      key: 'created',
      header: 'Created',
      render: (o) => (
        <span className="text-xs text-[var(--text-secondary)]">{formatDateTime(o.created_at)}</span>
      ),
    },
    {
      key: 'actions',
      header: '',
      className: 'text-right',
      render: (o) => (
        <Button
          size="sm"
          variant={o.status === 'active' ? 'danger' : 'secondary'}
          onClick={() => setToggleTarget(o)}
        >
          {o.status === 'active' ? 'Suspend' : 'Activate'}
        </Button>
      ),
    },
  ]

  const stats = [
    { label: 'Total Organizations', value: overview?.total_organizations ?? 0 },
    { label: 'Active Tenants', value: overview?.active_organizations ?? 0 },
    { label: 'Total Users', value: overview?.total_users ?? 0 },
    { label: 'Total Appointments', value: overview?.total_appointments ?? 0 },
  ]

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-[var(--text-primary)]">
            Platform Super Admin
          </h2>
          <p className="text-sm text-[var(--text-secondary)]">
            Manage tenant organizations, activation states, and platform metrics.
          </p>
        </div>
        <Button variant="secondary" size="sm" onClick={load} leftIcon={<RefreshCw className="h-3.5 w-3.5" />}>
          Refresh
        </Button>
      </div>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {stats.map((s) => (
          <Card key={s.label} className="p-5">
            <p className="text-xs font-medium text-[var(--text-secondary)]">{s.label}</p>
            {loading ? (
              <Skeleton className="mt-2 h-7 w-16" />
            ) : (
              <p className="mt-2 text-2xl font-semibold tabular-nums text-[var(--text-primary)]">
                {s.value}
              </p>
            )}
          </Card>
        ))}
      </div>

      <DataTable
        data={orgs}
        columns={columns}
        keyExtractor={(o) => o.id}
        loading={loading}
        error={error}
        onRetry={load}
        searchPlaceholder="Search organizations by name or slug..."
        searchFilter={(o, q) =>
          o.name.toLowerCase().includes(q) || o.slug.toLowerCase().includes(q)
        }
        filterOptions={[
          { label: 'Active', value: 'active' },
          { label: 'Suspended', value: 'suspended' },
        ]}
        statusFilter={(o, val) => o.status === val}
        emptyIcon={<Building2 className="h-5 w-5" />}
        emptyTitle="No organizations"
        emptyDescription="Registered healthcare organizations will appear here."
      />

      <ConfirmDialog
        open={Boolean(toggleTarget)}
        onClose={() => setToggleTarget(null)}
        onConfirm={handleToggleStatus}
        loading={updating}
        danger={toggleTarget?.status === 'active'}
        title={toggleTarget?.status === 'active' ? 'Suspend organization?' : 'Activate organization?'}
        description={
          toggleTarget?.status === 'active'
            ? `Suspending ${toggleTarget.name} will immediately block all member logins and API requests for this tenant.`
            : `Reactivate ${toggleTarget?.name} so members can resume operations.`
        }
        confirmLabel={toggleTarget?.status === 'active' ? 'Suspend' : 'Activate'}
      />
    </div>
  )
}
