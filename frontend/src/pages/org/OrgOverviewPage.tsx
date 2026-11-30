import { Building2, CalendarClock, ListOrdered, RefreshCw, Stethoscope, Users } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ApiError } from '../../api/client'
import { StatusBadge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Card, CardHeader } from '../../components/ui/Card'
import { Skeleton } from '../../components/ui/Skeleton'
import { clinicalApi, orgApi } from '../../services/apiServices'
import type { Appointment, Branch, OrgDoctor, OrgPatient, QueueEntry } from '../../types'
import { formatDateTime } from '../../utils/format'

export function OrgOverviewPage() {
  const [branches, setBranches] = useState<Branch[]>([])
  const [doctors, setDoctors] = useState<OrgDoctor[]>([])
  const [patients, setPatients] = useState<OrgPatient[]>([])
  const [appointments, setAppointments] = useState<Appointment[]>([])
  const [queues, setQueues] = useState<QueueEntry[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [br, doc, pat, appt, q] = await Promise.all([
        orgApi.listBranches(),
        clinicalApi.listDoctors(),
        clinicalApi.listPatients(),
        clinicalApi.listAppointments(),
        clinicalApi.listQueues(),
      ])
      setBranches(br.branches || [])
      setDoctors(doc.doctors || [])
      setPatients(pat.patients || [])
      setAppointments(appt.appointments || [])
      setQueues(q.queues || [])
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load organization overview.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const activeQueue = queues.filter(
    (q) => q.status === 'waiting' || q.status === 'called' || q.status === 'in_consultation',
  )

  const metrics = [
    { label: 'Branches', value: branches.length, icon: Building2, to: '/org/branches' },
    { label: 'Doctors', value: doctors.length, icon: Stethoscope, to: '/org/staff' },
    { label: 'Patients', value: patients.length, icon: Users, to: '/desk' },
    { label: 'Active Queue', value: activeQueue.length, icon: ListOrdered, to: '/desk' },
  ]

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-[var(--text-primary)]">
            Organization Operations
          </h2>
          <p className="text-sm text-[var(--text-secondary)]">
            Tenant-isolated overview of branches, clinical staff, appointments, and queues.
          </p>
        </div>
        <Button variant="secondary" size="sm" onClick={load} leftIcon={<RefreshCw className="h-3.5 w-3.5" />}>
          Refresh
        </Button>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
          {error}
        </div>
      )}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {metrics.map((m) => {
          const Icon = m.icon
          return (
            <Link key={m.label} to={m.to} className="block">
              <Card className="p-5 transition-colors hover:border-[var(--border-strong)]">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-medium text-[var(--text-secondary)]">{m.label}</span>
                  <Icon className="h-4 w-4 text-[var(--text-muted)]" />
                </div>
                {loading ? (
                  <Skeleton className="mt-2 h-7 w-14" />
                ) : (
                  <p className="mt-2 text-2xl font-semibold tabular-nums text-[var(--text-primary)]">
                    {m.value}
                  </p>
                )}
              </Card>
            </Link>
          )
        })}
      </div>

      <Card>
        <CardHeader
          title="Recent Organization Appointments"
          description={`${appointments.length} total appointment(s)`}
          action={
            <Link to="/desk" className="text-xs font-medium text-[var(--accent-text)] hover:underline">
              Open Front Desk
            </Link>
          }
        />
        {loading ? (
          <div className="space-y-3 p-5">
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
          </div>
        ) : appointments.length === 0 ? (
          <div className="flex items-center gap-3 p-5 text-sm text-[var(--text-secondary)]">
            <CalendarClock className="h-4 w-4 text-[var(--text-muted)]" />
            <span>No appointments booked in this organization yet.</span>
          </div>
        ) : (
          <div className="divide-y divide-[var(--border-default)]">
            {appointments.slice(0, 6).map((a) => (
              <div key={a.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
                <div>
                  <p className="text-sm font-medium text-[var(--text-primary)]">
                    {a.patient?.name || `Patient #${a.patient_id}`} →{' '}
                    {a.doctor?.user?.name || `Doctor #${a.doctor_id}`}
                  </p>
                  <p className="text-xs text-[var(--text-secondary)]">
                    {a.branch?.name ? `${a.branch.name} · ` : ''}
                    {formatDateTime(a.start_at)}
                  </p>
                </div>
                <StatusBadge status={a.status} />
              </div>
            ))}
          </div>
        )}
      </Card>
    </div>
  )
}
