import { FileText } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { ApiError } from '../../api/client'
import { Badge } from '../../components/ui/Badge'
import { DataTable, type Column } from '../../components/ui/DataTable'
import { orgApi } from '../../services/apiServices'
import type { AuditLog } from '../../types'
import { formatDateTime } from '../../utils/format'

export function OrgAuditLogsPage() {
  const [logs, setLogs] = useState<AuditLog[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await orgApi.listAuditLogs()
      setLogs(res.audit_logs || [])
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load audit logs.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const columns: Column<AuditLog>[] = [
    {
      key: 'time',
      header: 'Timestamp',
      render: (l) => (
        <span className="font-mono-tabular text-xs text-[var(--text-secondary)]">
          {formatDateTime(l.created_at)}
        </span>
      ),
    },
    {
      key: 'actor',
      header: 'Actor',
      render: (l) => <span className="font-mono-tabular text-xs">User #{l.actor_user_id}</span>,
    },
    {
      key: 'action',
      header: 'Action',
      render: (l) => <Badge variant="info">{l.action}</Badge>,
    },
    {
      key: 'entity',
      header: 'Entity',
      render: (l) => (
        <span className="font-mono-tabular text-xs">
          {l.entity_type} #{l.entity_id}
        </span>
      ),
    },
    {
      key: 'meta',
      header: 'Metadata',
      render: (l) => (
        <span className="font-mono-tabular block max-w-xs truncate text-xs text-[var(--text-muted)]">
          {l.metadata}
        </span>
      ),
    },
  ]

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-[var(--text-primary)]">Audit Logs</h2>
        <p className="text-sm text-[var(--text-secondary)]">
          Immutable trail of appointments, queue actions, schedule changes, and permissions.
        </p>
      </div>

      <DataTable
        data={logs}
        columns={columns}
        keyExtractor={(l) => l.id}
        loading={loading}
        error={error}
        onRetry={load}
        searchPlaceholder="Search by action or entity..."
        searchFilter={(l, q) =>
          l.action.toLowerCase().includes(q) || l.entity_type.toLowerCase().includes(q)
        }
        emptyIcon={<FileText className="h-5 w-5" />}
        emptyTitle="No audit entries"
        emptyDescription="Actions taken within this organization will be logged here."
      />
    </div>
  )
}
