import { CheckCircle2, Play, RefreshCw } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { ApiError } from '../../api/client'
import { StatusBadge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Card, CardHeader } from '../../components/ui/Card'
import { DataTable, type Column } from '../../components/ui/DataTable'
import { useToast } from '../../contexts/ToastContext'
import { clinicalApi } from '../../services/apiServices'
import type { Appointment, QueueEntry } from '../../types'
import { formatDateTime } from '../../utils/format'

export function DoctorWorkspacePage() {
  const { toast } = useToast()
  const [appointments, setAppointments] = useState<Appointment[]>([])
  const [queues, setQueues] = useState<QueueEntry[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [aRes, qRes] = await Promise.all([
        clinicalApi.listAppointments(),
        clinicalApi.listQueues(),
      ])
      setAppointments(aRes.appointments || [])
      setQueues(qRes.queues || [])
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load doctor workspace.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const activeQueues = queues.filter(
    (q) => q.status === 'waiting' || q.status === 'called' || q.status === 'in_consultation',
  )

  const runAction = async (fn: () => Promise<unknown>, title: string) => {
    try {
      await fn()
      toast({ title, variant: 'success' })
      await load()
    } catch (err) {
      toast({ title: 'Action failed', description: err instanceof ApiError ? err.message : undefined, variant: 'error' })
    }
  }

  const columns: Column<Appointment>[] = [
    {
      key: 'patient',
      header: 'Patient',
      render: (a) => (
        <div>
          <p className="font-medium text-[var(--text-primary)]">{a.patient?.name || `Patient #${a.patient_id}`}</p>
          <p className="text-xs text-[var(--text-secondary)]">{a.patient?.phone || a.patient?.email}</p>
        </div>
      ),
    },
    {
      key: 'branch',
      header: 'Branch',
      render: (a) => <span className="text-xs text-[var(--text-secondary)]">{a.branch?.name || `#${a.branch_id}`}</span>,
    },
    {
      key: 'time',
      header: 'Scheduled',
      render: (a) => <span className="text-xs text-[var(--text-secondary)]">{formatDateTime(a.start_at)}</span>,
    },
    {
      key: 'status',
      header: 'Status',
      render: (a) => <StatusBadge status={a.status} />,
    },
  ]

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-[var(--text-primary)]">Doctor Consultation Queue</h2>
          <p className="text-sm text-[var(--text-secondary)]">
            {activeQueues.length} patient(s) in your active queue today.
          </p>
        </div>
        <Button variant="secondary" size="sm" onClick={load} leftIcon={<RefreshCw className="h-3.5 w-3.5" />}>
          Refresh
        </Button>
      </div>

      <Card>
        <CardHeader title="Active Patient Queue" description="Start and complete consultations in order" />
        <div className="divide-y divide-[var(--border-default)]">
          {activeQueues.length === 0 ? (
            <p className="p-5 text-xs text-[var(--text-secondary)]">No patients waiting in your queue.</p>
          ) : (
            activeQueues.map((q) => (
              <div key={q.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
                <div className="flex items-center gap-3">
                  <span className="font-mono-tabular flex h-9 w-9 items-center justify-center rounded-lg bg-[var(--accent-soft)] text-xs font-bold text-[var(--accent-text)]">
                    T-{q.token_number}
                  </span>
                  <div>
                    <div className="flex items-center gap-2">
                      <p className="text-sm font-medium text-[var(--text-primary)]">
                        {q.patient?.name || `Patient #${q.patient_id}`}
                      </p>
                      <StatusBadge status={q.status} />
                    </div>
                    <p className="text-xs text-[var(--text-secondary)]">
                      Position #{q.position} · {q.branch?.name}
                    </p>
                  </div>
                </div>
                <div className="flex gap-2">
                  {(q.status === 'waiting' || q.status === 'called') && (
                    <Button
                      size="sm"
                      variant="secondary"
                      leftIcon={<Play className="h-3.5 w-3.5" />}
                      onClick={() => runAction(() => clinicalApi.startQueue(q.id), 'Consultation started')}
                    >
                      Start
                    </Button>
                  )}
                  {(q.status === 'in_consultation' || q.status === 'called' || q.status === 'waiting') && (
                    <Button
                      size="sm"
                      leftIcon={<CheckCircle2 className="h-3.5 w-3.5" />}
                      onClick={() => runAction(() => clinicalApi.completeQueue(q.id), 'Consultation completed')}
                    >
                      Complete
                    </Button>
                  )}
                </div>
              </div>
            ))
          )}
        </div>
      </Card>

      <DataTable
        data={appointments}
        columns={columns}
        keyExtractor={(a) => a.id}
        loading={loading}
        error={error}
        onRetry={load}
        searchPlaceholder="Search appointments by patient..."
        searchFilter={(a, q) => (a.patient?.name || '').toLowerCase().includes(q)}
        filterOptions={[
          { label: 'Confirmed', value: 'confirmed' },
          { label: 'Waiting', value: 'waiting' },
          { label: 'In Consultation', value: 'in_consultation' },
          { label: 'Completed', value: 'completed' },
        ]}
        statusFilter={(a, val) => a.status === val}
      />
    </div>
  )
}
