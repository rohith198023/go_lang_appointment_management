import { CalendarPlus, CheckCircle2, Play, RefreshCw, UserCheck, UserPlus, Volume2 } from 'lucide-react'
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { ApiError } from '../../api/client'
import { StatusBadge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Card, CardHeader } from '../../components/ui/Card'
import { DataTable, type Column } from '../../components/ui/DataTable'
import { Input, Select } from '../../components/ui/Input'
import { Modal } from '../../components/ui/Modal'
import { useAuth } from '../../contexts/AuthContext'
import { useToast } from '../../contexts/ToastContext'
import { clinicalApi, orgApi } from '../../services/apiServices'
import type { Appointment, Branch, OrgDoctor, OrgPatient, QueueEntry, TimeSlot } from '../../types'
import { formatDateTime } from '../../utils/format'

export function FrontDeskPage() {
  const { activeOrgId } = useAuth()
  const { toast } = useToast()

  const [appointments, setAppointments] = useState<Appointment[]>([])
  const [queues, setQueues] = useState<QueueEntry[]>([])
  const [doctors, setDoctors] = useState<OrgDoctor[]>([])
  const [patients, setPatients] = useState<OrgPatient[]>([])
  const [branches, setBranches] = useState<Branch[]>([])
  const [loading, setLoading] = useState(true)

  // Register patient modal
  const [patOpen, setPatOpen] = useState(false)
  const [patName, setPatName] = useState('')
  const [patEmail, setPatEmail] = useState('')
  const [patPhone, setPatPhone] = useState('')

  // Book appointment modal
  const [bookOpen, setBookOpen] = useState(false)
  const [bookBranchId, setBookBranchId] = useState('')
  const [bookDoctorId, setBookDoctorId] = useState('')
  const [bookPatientId, setBookPatientId] = useState('')
  const [bookDate, setBookDate] = useState(() => new Date().toISOString().slice(0, 10))
  const [slots, setSlots] = useState<TimeSlot[]>([])
  const [slotReason, setSlotReason] = useState('')
  const [selectedSlot, setSelectedSlot] = useState('')
  const [loadingSlots, setLoadingSlots] = useState(false)
  const [saving, setSaving] = useState(false)

  // Call next controls
  const [callDoctorId, setCallDoctorId] = useState('')
  const [callBranchId, setCallBranchId] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [aRes, qRes, dRes, pRes, bRes] = await Promise.all([
        clinicalApi.listAppointments(),
        clinicalApi.listQueues(),
        clinicalApi.listDoctors(),
        clinicalApi.listPatients(),
        orgApi.listBranches(),
      ])
      setAppointments(aRes.appointments || [])
      setQueues(qRes.queues || [])
      const dList = dRes.doctors || []
      const pList = pRes.patients || []
      const bList = bRes.branches || []
      setDoctors(dList)
      setPatients(pList)
      setBranches(bList)
      if (dList.length > 0) {
        if (!bookDoctorId) setBookDoctorId(String(dList[0].id))
        if (!callDoctorId) setCallDoctorId(String(dList[0].id))
      }
      if (bList.length > 0) {
        if (!bookBranchId) setBookBranchId(String(bList[0].id))
        if (!callBranchId) setCallBranchId(String(bList[0].id))
      }
      if (pList.length > 0 && !bookPatientId) setBookPatientId(String(pList[0].id))
    } catch (err) {
      toast({
        title: 'Failed to load front desk data',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setLoading(false)
    }
  }, [bookDoctorId, callDoctorId, bookBranchId, callBranchId, bookPatientId, toast])

  useEffect(() => {
    load()
  }, [load])

  const fetchSlots = useCallback(async () => {
    if (!activeOrgId || !bookDoctorId || !bookBranchId || !bookDate) return
    setLoadingSlots(true)
    setSelectedSlot('')
    setSlotReason('')
    try {
      const res = await clinicalApi.getAvailableSlots(
        activeOrgId,
        Number(bookDoctorId),
        Number(bookBranchId),
        bookDate,
      )
      setSlots(res.slots || [])
      setSlotReason(res.reason || '')
    } catch {
      setSlots([])
      setSlotReason('Unable to load availability.')
    } finally {
      setLoadingSlots(false)
    }
  }, [activeOrgId, bookDoctorId, bookBranchId, bookDate])

  useEffect(() => {
    if (bookOpen) fetchSlots()
  }, [bookOpen, fetchSlots])

  const handleRegisterPatient = async (e: FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      const res = await clinicalApi.createPatient({
        name: patName.trim(),
        email: patEmail.trim(),
        phone: patPhone.trim(),
      })
      toast({ title: 'Patient registered', variant: 'success' })
      setPatOpen(false)
      setPatName('')
      setPatEmail('')
      setPatPhone('')
      setBookPatientId(String(res.patient.id))
      await load()
    } catch (err) {
      toast({ title: 'Failed', description: err instanceof ApiError ? err.message : undefined, variant: 'error' })
    } finally {
      setSaving(false)
    }
  }

  const handleBook = async (e: FormEvent) => {
    e.preventDefault()
    if (!selectedSlot) {
      toast({ title: 'Select an available time slot', variant: 'error' })
      return
    }
    setSaving(true)
    try {
      const idemKey =
        typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
          ? crypto.randomUUID()
          : `desk-${Date.now()}-${Math.random().toString(36).slice(2)}`
      await clinicalApi.bookAppointment(
        {
          branch_id: Number(bookBranchId),
          doctor_id: Number(bookDoctorId),
          patient_id: Number(bookPatientId),
          start_at: selectedSlot,
        },
        idemKey,
      )
      toast({ title: 'Appointment booked', variant: 'success' })
      setBookOpen(false)
      await load()
    } catch (err) {
      toast({ title: 'Booking failed', description: err instanceof ApiError ? err.message : undefined, variant: 'error' })
    } finally {
      setSaving(false)
    }
  }

  const handleCheckIn = async (apptId: number) => {
    try {
      const res = await clinicalApi.checkIn(apptId)
      toast({ title: `Checked in — Token #${res.queue_entry.token_number}`, variant: 'success' })
      await load()
    } catch (err) {
      toast({ title: 'Check-in failed', description: err instanceof ApiError ? err.message : undefined, variant: 'error' })
    }
  }

  const handleCallNext = async () => {
    if (!callDoctorId || !callBranchId) return
    try {
      const res = await clinicalApi.callNext(Number(callDoctorId), Number(callBranchId))
      toast({ title: `Called Token #${res.queue_entry.token_number}`, variant: 'success' })
      await load()
    } catch (err) {
      toast({ title: 'Cannot call next', description: err instanceof ApiError ? err.message : undefined, variant: 'error' })
    }
  }

  const runQueueAction = async (fn: () => Promise<unknown>, label: string) => {
    try {
      await fn()
      toast({ title: label, variant: 'success' })
      await load()
    } catch (err) {
      toast({ title: 'Action failed', description: err instanceof ApiError ? err.message : undefined, variant: 'error' })
    }
  }

  const apptColumns: Column<Appointment>[] = [
    {
      key: 'patient',
      header: 'Patient',
      render: (a) => (
        <div>
          <p className="font-medium text-[var(--text-primary)]">{a.patient?.name || `#${a.patient_id}`}</p>
          <p className="text-xs text-[var(--text-secondary)]">{a.patient?.phone || a.patient?.email}</p>
        </div>
      ),
    },
    {
      key: 'doctor',
      header: 'Doctor',
      render: (a) => (
        <span className="text-sm text-[var(--text-primary)]">
          {a.doctor?.user?.name || `Doctor #${a.doctor_id}`}
        </span>
      ),
    },
    {
      key: 'time',
      header: 'Slot',
      render: (a) => <span className="text-xs text-[var(--text-secondary)]">{formatDateTime(a.start_at)}</span>,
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
      render: (a) => (
        <div className="inline-flex gap-1.5">
          {a.status === 'confirmed' && (
            <Button size="sm" leftIcon={<UserCheck className="h-3.5 w-3.5" />} onClick={() => handleCheckIn(a.id)}>
              Check in
            </Button>
          )}
          {(a.status === 'confirmed' || a.status === 'pending_confirmation') && (
            <Button
              size="sm"
              variant="secondary"
              onClick={() => runQueueAction(() => clinicalApi.transitionAppointment(a.id, 'cancelled', 'Cancelled by front desk'), 'Appointment cancelled')}
            >
              Cancel
            </Button>
          )}
        </div>
      ),
    },
  ]

  const activeQueues = queues.filter(
    (q) => q.status === 'waiting' || q.status === 'called' || q.status === 'in_consultation',
  )

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-[var(--text-primary)]">Front Desk &amp; Queue</h2>
          <p className="text-sm text-[var(--text-secondary)]">
            Register patients, book slots, check in arrivals, and manage live queues.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" size="sm" onClick={load} leftIcon={<RefreshCw className="h-3.5 w-3.5" />}>
            Refresh
          </Button>
          <Button variant="secondary" size="sm" onClick={() => setPatOpen(true)} leftIcon={<UserPlus className="h-3.5 w-3.5" />}>
            Register patient
          </Button>
          <Button size="sm" onClick={() => setBookOpen(true)} leftIcon={<CalendarPlus className="h-3.5 w-3.5" />}>
            Book appointment
          </Button>
        </div>
      </div>

      {/* Live Queue Control Card */}
      <Card>
        <CardHeader
          title="Live Queue Board"
          description={`${activeQueues.length} active patient(s) in queue`}
          action={
            <div className="flex flex-wrap items-center gap-2">
              <select
                value={callBranchId}
                onChange={(e) => setCallBranchId(e.target.value)}
                aria-label="Queue branch"
                className="h-8 rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] px-2 text-xs"
              >
                {branches.map((b) => (
                  <option key={b.id} value={b.id}>{b.name}</option>
                ))}
              </select>
              <select
                value={callDoctorId}
                onChange={(e) => setCallDoctorId(e.target.value)}
                aria-label="Queue doctor"
                className="h-8 rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] px-2 text-xs"
              >
                {doctors.map((d) => (
                  <option key={d.id} value={d.id}>{d.user?.name || `Doctor #${d.id}`}</option>
                ))}
              </select>
              <Button size="sm" leftIcon={<Volume2 className="h-3.5 w-3.5" />} onClick={handleCallNext}>
                Call next
              </Button>
            </div>
          }
        />
        <div className="divide-y divide-[var(--border-default)]">
          {activeQueues.length === 0 ? (
            <p className="p-5 text-xs text-[var(--text-secondary)]">No patients waiting in the queue.</p>
          ) : (
            activeQueues.map((q) => (
              <div key={q.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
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
                      {q.doctor?.user?.name || `Doctor #${q.doctor_id}`} · Pos #{q.position}
                    </p>
                  </div>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {(q.status === 'waiting' || q.status === 'called') && (
                    <Button
                      size="sm"
                      variant="secondary"
                      leftIcon={<Play className="h-3 w-3" />}
                      onClick={() => runQueueAction(() => clinicalApi.startQueue(q.id), 'Consultation started')}
                    >
                      Start
                    </Button>
                  )}
                  {(q.status === 'in_consultation' || q.status === 'called') && (
                    <Button
                      size="sm"
                      leftIcon={<CheckCircle2 className="h-3 w-3" />}
                      onClick={() => runQueueAction(() => clinicalApi.completeQueue(q.id), 'Consultation completed')}
                    >
                      Complete
                    </Button>
                  )}
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => runQueueAction(() => clinicalApi.skipQueue(q.id), 'Patient skipped')}
                  >
                    Skip
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => runQueueAction(() => clinicalApi.noShowQueue(q.id), 'Marked no-show')}
                  >
                    No-show
                  </Button>
                </div>
              </div>
            ))
          )}
        </div>
      </Card>

      <DataTable
        data={appointments}
        columns={apptColumns}
        keyExtractor={(a) => a.id}
        loading={loading}
        searchPlaceholder="Search appointments by patient or doctor..."
        searchFilter={(a, q) =>
          (a.patient?.name || '').toLowerCase().includes(q) ||
          (a.doctor?.user?.name || '').toLowerCase().includes(q)
        }
        filterOptions={[
          { label: 'Confirmed', value: 'confirmed' },
          { label: 'Waiting', value: 'waiting' },
          { label: 'In Consultation', value: 'in_consultation' },
          { label: 'Completed', value: 'completed' },
          { label: 'Cancelled', value: 'cancelled' },
        ]}
        statusFilter={(a, val) => a.status === val}
      />

      {/* Register Walk-in Patient Modal */}
      <Modal open={patOpen} onClose={() => setPatOpen(false)} title="Register Patient">
        <form onSubmit={handleRegisterPatient} className="space-y-4">
          <Input label="Full name" value={patName} onChange={(e) => setPatName(e.target.value)} required />
          <Input label="Email" type="email" value={patEmail} onChange={(e) => setPatEmail(e.target.value)} />
          <Input label="Phone" value={patPhone} onChange={(e) => setPatPhone(e.target.value)} />
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="secondary" onClick={() => setPatOpen(false)}>Cancel</Button>
            <Button type="submit" loading={saving}>Register</Button>
          </div>
        </form>
      </Modal>

      {/* Book Appointment Modal */}
      <Modal open={bookOpen} onClose={() => setBookOpen(false)} title="Book Appointment">
        <form onSubmit={handleBook} className="space-y-4">
          <Select label="Patient" value={bookPatientId} onChange={(e) => setBookPatientId(e.target.value)} required>
            {patients.map((p) => (
              <option key={p.id} value={p.id}>{p.name} ({p.phone || p.email || `#${p.id}`})</option>
            ))}
          </Select>
          <div className="grid grid-cols-2 gap-3">
            <Select label="Branch" value={bookBranchId} onChange={(e) => setBookBranchId(e.target.value)}>
              {branches.map((b) => (
                <option key={b.id} value={b.id}>{b.name}</option>
              ))}
            </Select>
            <Select label="Doctor" value={bookDoctorId} onChange={(e) => setBookDoctorId(e.target.value)}>
              {doctors.map((d) => (
                <option key={d.id} value={d.id}>{d.user?.name || `Doctor #${d.id}`}</option>
              ))}
            </Select>
          </div>
          <Input label="Date" type="date" value={bookDate} onChange={(e) => setBookDate(e.target.value)} required />
          <div className="space-y-1.5">
            <label className="block text-xs font-medium text-[var(--text-secondary)]">Available Slots</label>
            {loadingSlots ? (
              <p className="text-xs text-[var(--text-muted)]">Calculating availability...</p>
            ) : slots.length === 0 ? (
              <p className="text-xs text-rose-600 dark:text-rose-400">
                {slotReason || 'No available slots for this date.'}
              </p>
            ) : (
              <div className="grid max-h-40 grid-cols-3 gap-2 overflow-y-auto">
                {slots.map((s) => (
                  <button
                    key={s.start_at}
                    type="button"
                    onClick={() => setSelectedSlot(s.start_at)}
                    className={`rounded-lg border px-2 py-1.5 font-mono-tabular text-xs font-medium transition-colors ${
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
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="secondary" onClick={() => setBookOpen(false)}>Cancel</Button>
            <Button type="submit" loading={saving} disabled={!selectedSlot}>Confirm booking</Button>
          </div>
        </form>
      </Modal>
    </div>
  )
}
