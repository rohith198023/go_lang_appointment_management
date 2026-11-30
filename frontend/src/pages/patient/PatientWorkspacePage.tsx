import { Calendar, Clock, RefreshCw } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { ApiError } from '../../api/client'
import { StatusBadge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Card, CardHeader } from '../../components/ui/Card'
import { DataTable, type Column } from '../../components/ui/DataTable'
import { Input, Select } from '../../components/ui/Input'
import { ConfirmDialog, Modal } from '../../components/ui/Modal'
import { useAuth } from '../../contexts/AuthContext'
import { useToast } from '../../contexts/ToastContext'
import { authApi, clinicalApi } from '../../services/apiServices'
import type { Appointment, Branch, Organization, OrgDoctor, QueueEntry, TimeSlot } from '../../types'
import { formatDateTime } from '../../utils/format'

export function PatientWorkspacePage() {
  const { activeOrgId, switchOrganization, refreshSession } = useAuth()
  const { toast } = useToast()

  const [orgs, setOrgs] = useState<Organization[]>([])
  const [selectedOrgId, setSelectedOrgId] = useState<number>(activeOrgId || 0)
  const [branches, setBranches] = useState<Branch[]>([])
  const [doctors, setDoctors] = useState<OrgDoctor[]>([])
  const [branchId, setBranchId] = useState('')
  const [doctorId, setDoctorId] = useState('')
  const [dateStr, setDateStr] = useState(() => new Date().toISOString().slice(0, 10))
  const [slots, setSlots] = useState<TimeSlot[]>([])
  const [slotReason, setSlotReason] = useState<string>('')
  const [selectedSlot, setSelectedSlot] = useState('')
  const [notes, setNotes] = useState('')
  const [loadingSlots, setLoadingSlots] = useState(false)
  const [booking, setBooking] = useState(false)
  const slotReqSeq = useRef(0)

  const [appointments, setAppointments] = useState<Appointment[]>([])
  const [queues, setQueues] = useState<QueueEntry[]>([])
  const [loadingData, setLoadingData] = useState(true)
  const [cancelTarget, setCancelTarget] = useState<Appointment | null>(null)
  const [reschedTarget, setReschedTarget] = useState<Appointment | null>(null)
  const [reschedDate, setReschedDate] = useState(() => new Date().toISOString().slice(0, 10))
  const [reschedSlots, setReschedSlots] = useState<TimeSlot[]>([])
  const [reschedReason, setReschedReason] = useState('')
  const [reschedSlot, setReschedSlot] = useState('')

  const loadDiscovery = useCallback(async () => {
    const res = await clinicalApi.listPublicOrganizations()
    const list = res.organizations || []
    setOrgs(list)
    if (list.length > 0 && !selectedOrgId) {
      setSelectedOrgId(activeOrgId || list[0].id)
    }
  }, [activeOrgId, selectedOrgId])

  const loadOrgBranches = useCallback(async (orgId: number) => {
    if (!orgId) return
    const res = await clinicalApi.listPublicOrgDoctors(orgId)
    const brs = res.organization.branches || []
    setBranches(brs)
    setBranchId(brs[0] ? String(brs[0].id) : '')
  }, [])

  const loadBranchDoctors = useCallback(async (orgId: number, bId: string) => {
    if (!orgId || !bId) {
      setDoctors([])
      setDoctorId('')
      return
    }
    const res = await clinicalApi.listPublicOrgDoctors(orgId, Number(bId))
    const docs = res.doctors || []
    setDoctors(docs)
    setDoctorId(docs[0] ? String(docs[0].id) : '')
  }, [])

  const loadMyRecords = useCallback(async () => {
    if (!activeOrgId) {
      setLoadingData(false)
      return
    }
    setLoadingData(true)
    try {
      const [aRes, qRes] = await Promise.all([
        clinicalApi.listAppointments(),
        clinicalApi.listQueues(),
      ])
      setAppointments(aRes.appointments || [])
      setQueues(qRes.queues || [])
    } catch {
      setAppointments([])
      setQueues([])
    } finally {
      setLoadingData(false)
    }
  }, [activeOrgId])

  useEffect(() => {
    loadDiscovery()
  }, [loadDiscovery])

  useEffect(() => {
    if (selectedOrgId) loadOrgBranches(selectedOrgId)
  }, [selectedOrgId, loadOrgBranches])

  useEffect(() => {
    if (selectedOrgId && branchId) {
      loadBranchDoctors(selectedOrgId, branchId)
    }
  }, [selectedOrgId, branchId, loadBranchDoctors])

  useEffect(() => {
    loadMyRecords()
  }, [loadMyRecords])

  const fetchSlots = useCallback(async () => {
    const reqId = ++slotReqSeq.current
    if (!selectedOrgId || !doctorId || !branchId || !dateStr) {
      setSlots([])
      setSlotReason('')
      return
    }
    setLoadingSlots(true)
    setSelectedSlot('')
    setSlotReason('')
    try {
      const res = await clinicalApi.getAvailableSlots(
        selectedOrgId,
        Number(doctorId),
        Number(branchId),
        dateStr,
      )
      if (reqId !== slotReqSeq.current) return
      setSlots(res.slots || [])
      setSlotReason(res.reason || '')
    } catch (err) {
      if (reqId !== slotReqSeq.current) return
      setSlots([])
      setSlotReason(err instanceof ApiError ? err.message : 'Unable to load availability.')
    } finally {
      if (reqId === slotReqSeq.current) {
        setLoadingSlots(false)
      }
    }
  }, [selectedOrgId, doctorId, branchId, dateStr])

  useEffect(() => {
    fetchSlots()
  }, [fetchSlots])

  const handleOrgChange = (nextOrgId: number) => {
    if (nextOrgId === selectedOrgId) return
    setSelectedOrgId(nextOrgId)
    setBranches([])
    setBranchId('')
    setDoctors([])
    setDoctorId('')
    setSlots([])
    setSelectedSlot('')
    setSlotReason('')
  }

  const handleBranchChange = (nextBranchId: string) => {
    if (nextBranchId === branchId) return
    setBranchId(nextBranchId)
    setDoctors([])
    setDoctorId('')
    setSlots([])
    setSelectedSlot('')
    setSlotReason('')
  }

  const handleDoctorChange = (nextDoctorId: string) => {
    setDoctorId(nextDoctorId)
    setSlots([])
    setSelectedSlot('')
    setSlotReason('')
  }

  const handleDateChange = (nextDate: string) => {
    setDateStr(nextDate)
    setSlots([])
    setSelectedSlot('')
    setSlotReason('')
  }

  const handleBook = async (e: FormEvent) => {
    e.preventDefault()
    if (!selectedOrgId || !selectedSlot) return
    setBooking(true)
    try {
      if (selectedOrgId !== activeOrgId) {
        await authApi.joinOrganizationAsPatient(selectedOrgId)
        await refreshSession()
        await switchOrganization(selectedOrgId)
      }
      const idemKey =
        typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
          ? crypto.randomUUID()
          : `pat-${Date.now()}-${Math.random().toString(36).slice(2)}`
      await clinicalApi.bookAppointment(
        {
          branch_id: Number(branchId),
          doctor_id: Number(doctorId),
          start_at: selectedSlot,
          notes: notes.trim(),
        },
        idemKey,
      )
      toast({ title: 'Appointment booked successfully', variant: 'success' })
      setNotes('')
      await Promise.all([fetchSlots(), loadMyRecords()])
    } catch (err) {
      toast({
        title: 'Booking failed',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setBooking(false)
    }
  }

  const handleCancel = async () => {
    if (!cancelTarget) return
    try {
      await clinicalApi.transitionAppointment(cancelTarget.id, 'cancelled', 'Cancelled by patient')
      toast({ title: 'Appointment cancelled', variant: 'success' })
      setCancelTarget(null)
      await Promise.all([fetchSlots(), loadMyRecords()])
    } catch (err) {
      toast({
        title: 'Cannot cancel',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    }
  }

  useEffect(() => {
    if (!reschedTarget || !activeOrgId) return
    clinicalApi
      .getAvailableSlots(activeOrgId, reschedTarget.doctor_id, reschedTarget.branch_id, reschedDate)
      .then((res) => {
        setReschedSlots(res.slots || [])
        setReschedReason(res.reason || '')
      })
      .catch(() => {
        setReschedSlots([])
        setReschedReason('Unable to load available slots.')
      })
  }, [reschedTarget, reschedDate, activeOrgId])

  const handleReschedule = async (e: FormEvent) => {
    e.preventDefault()
    if (!reschedTarget || !reschedSlot) return
    try {
      await clinicalApi.rescheduleAppointment(reschedTarget.id, reschedSlot)
      toast({ title: 'Appointment rescheduled', variant: 'success' })
      setReschedTarget(null)
      await Promise.all([fetchSlots(), loadMyRecords()])
    } catch (err) {
      toast({
        title: 'Reschedule failed',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    }
  }

  const activeQueue = queues.find(
    (q) => q.status === 'waiting' || q.status === 'called' || q.status === 'in_consultation',
  )

  const columns: Column<Appointment>[] = [
    {
      key: 'doctor',
      header: 'Doctor',
      render: (a) => (
        <div>
          <p className="font-medium text-[var(--text-primary)]">
            {a.doctor?.user?.name || `Doctor #${a.doctor_id}`}
          </p>
          <p className="text-xs text-[var(--text-secondary)]">{a.doctor?.specialization}</p>
        </div>
      ),
    },
    {
      key: 'branch',
      header: 'Branch',
      render: (a) => <span className="text-xs text-[var(--text-secondary)]">{a.branch?.name}</span>,
    },
    {
      key: 'time',
      header: 'Time',
      render: (a) => (
        <span className="text-xs text-[var(--text-secondary)]">{formatDateTime(a.start_at)}</span>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      render: (a) => <StatusBadge status={a.status} />,
    },
    {
      key: 'actions',
      header: '',
      className: 'text-right',
      render: (a) => {
        if (a.status !== 'confirmed' && a.status !== 'pending_confirmation') return null
        return (
          <div className="inline-flex gap-1.5">
            <Button size="sm" variant="secondary" onClick={() => setReschedTarget(a)}>
              Reschedule
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setCancelTarget(a)}>
              Cancel
            </Button>
          </div>
        )
      },
    },
  ]

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-[var(--text-primary)]">Patient Care Portal</h2>
          <p className="text-sm text-[var(--text-secondary)]">
            Book live available slots, track your queue token, and manage appointments.
          </p>
        </div>
        <Button
          variant="secondary"
          size="sm"
          onClick={loadMyRecords}
          leftIcon={<RefreshCw className="h-3.5 w-3.5" />}
        >
          Refresh
        </Button>
      </div>

      {activeQueue && (
        <Card className="border-[var(--accent-primary)]/40 bg-[var(--accent-soft)]/30 p-5">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex items-center gap-4">
              <div className="font-mono-tabular flex h-12 w-12 items-center justify-center rounded-xl bg-[var(--accent-primary)] text-sm font-bold text-white">
                T-{activeQueue.token_number}
              </div>
              <div>
                <div className="flex items-center gap-2">
                  <p className="text-sm font-semibold text-[var(--text-primary)]">
                    Queue Position #{activeQueue.position}
                  </p>
                  <StatusBadge status={activeQueue.status} />
                </div>
                <p className="text-xs text-[var(--text-secondary)]">
                  {activeQueue.doctor?.user?.name} · {activeQueue.branch?.name}
                </p>
              </div>
            </div>
            <Clock className="h-5 w-5 text-[var(--accent-text)]" />
          </div>
        </Card>
      )}

      <Card>
        <CardHeader
          title="Book an Appointment"
          description="Select clinic, branch, doctor, and real-time slot"
        />
        <form onSubmit={handleBook} className="space-y-4 p-5">
          <div className="grid gap-3 sm:grid-cols-4">
            <Select
              label="Organization"
              value={selectedOrgId || ''}
              onChange={(e) => handleOrgChange(Number(e.target.value))}
            >
              {orgs.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.name}
                </option>
              ))}
            </Select>
            <Select
              label="Branch"
              value={branchId}
              onChange={(e) => handleBranchChange(e.target.value)}
            >
              {branches.length === 0 && <option value="">No branches</option>}
              {branches.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name}
                </option>
              ))}
            </Select>
            <Select
              label="Doctor"
              value={doctorId}
              onChange={(e) => handleDoctorChange(e.target.value)}
            >
              {doctors.length === 0 && <option value="">No doctors at branch</option>}
              {doctors.map((d) => (
                <option key={d.id} value={d.id}>
                  {d.user?.name || `Doctor #${d.id}`} ({d.specialization})
                </option>
              ))}
            </Select>
            <Input
              label="Date"
              type="date"
              value={dateStr}
              onChange={(e) => handleDateChange(e.target.value)}
              required
            />
          </div>

          <div className="space-y-2">
            <label className="block text-xs font-medium text-[var(--text-secondary)]">
              Available Time Slots
            </label>
            {loadingSlots ? (
              <p className="text-xs text-[var(--text-muted)]">Loading availability...</p>
            ) : !doctorId ? (
              <p className="text-xs text-[var(--text-secondary)]">
                Select a branch and doctor to view available slots.
              </p>
            ) : slots.length === 0 ? (
              <p className="rounded-lg border border-[var(--border-default)] bg-[var(--bg-subtle)]/50 px-3 py-2 text-xs text-[var(--text-secondary)]">
                {slotReason || 'No open slots available on this date.'}
              </p>
            ) : (
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4 md:grid-cols-6">
                {slots.map((s) => (
                  <button
                    key={s.start_at}
                    type="button"
                    onClick={() => setSelectedSlot(s.start_at)}
                    className={`rounded-lg border px-2.5 py-2 font-mono-tabular text-xs font-medium transition-colors ${
                      selectedSlot === s.start_at
                        ? 'border-[var(--accent-primary)] bg-[var(--accent-soft)] text-[var(--accent-text)]'
                        : 'border-[var(--border-default)] hover:bg-[var(--bg-subtle)]'
                    }`}
                  >
                    {s.label}
                  </button>
                ))}
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-end justify-between gap-3">
            <div className="min-w-[220px] flex-1">
              <Input
                label="Visit notes (optional)"
                placeholder="Reason for visit"
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
              />
            </div>
            <Button type="submit" loading={booking} disabled={!selectedSlot}>
              Book selected slot
            </Button>
          </div>
        </form>
      </Card>

      <DataTable
        data={appointments}
        columns={columns}
        keyExtractor={(a) => a.id}
        loading={loadingData}
        searchPlaceholder="Search your appointments..."
        searchFilter={(a, q) =>
          (a.doctor?.user?.name || '').toLowerCase().includes(q) ||
          (a.doctor?.specialization || '').toLowerCase().includes(q)
        }
        emptyIcon={<Calendar className="h-5 w-5" />}
        emptyTitle="No appointments yet"
        emptyDescription="Select an available slot above to book your consultation."
      />

      <ConfirmDialog
        open={Boolean(cancelTarget)}
        onClose={() => setCancelTarget(null)}
        onConfirm={handleCancel}
        title="Cancel appointment?"
        description="Cancellation is subject to the organization's cutoff policy."
        confirmLabel="Cancel appointment"
      />

      <Modal
        open={Boolean(reschedTarget)}
        onClose={() => setReschedTarget(null)}
        title="Reschedule Appointment"
      >
        <form onSubmit={handleReschedule} className="space-y-4">
          <Input
            label="New date"
            type="date"
            value={reschedDate}
            onChange={(e) => {
              setReschedDate(e.target.value)
              setReschedSlot('')
            }}
            required
          />
          {reschedSlots.length === 0 ? (
            <p className="text-xs text-[var(--text-secondary)]">
              {reschedReason || 'No open slots on selected date.'}
            </p>
          ) : (
            <div className="grid max-h-40 grid-cols-3 gap-2 overflow-y-auto">
              {reschedSlots.map((s) => (
                <button
                  key={s.start_at}
                  type="button"
                  onClick={() => setReschedSlot(s.start_at)}
                  className={`rounded-lg border px-2 py-1.5 font-mono-tabular text-xs font-medium ${
                    reschedSlot === s.start_at
                      ? 'border-[var(--accent-primary)] bg-[var(--accent-soft)] text-[var(--accent-text)]'
                      : 'border-[var(--border-default)]'
                  }`}
                >
                  {s.label}
                </button>
              ))}
            </div>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setReschedTarget(null)}>
              Cancel
            </Button>
            <Button type="submit" disabled={!reschedSlot}>
              Confirm reschedule
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  )
}
