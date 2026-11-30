import { CalendarPlus, Pencil, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { ApiError } from '../../api/client'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Card, CardHeader } from '../../components/ui/Card'
import { Input, Select } from '../../components/ui/Input'
import { ConfirmDialog, Modal } from '../../components/ui/Modal'
import { useToast } from '../../contexts/ToastContext'
import { clinicalApi, orgApi } from '../../services/apiServices'
import type { Branch, DoctorSchedule, OrgDoctor, ScheduleException } from '../../types'

const ORDERED_DAYS = [
  { idx: 1, label: 'Monday' },
  { idx: 2, label: 'Tuesday' },
  { idx: 3, label: 'Wednesday' },
  { idx: 4, label: 'Thursday' },
  { idx: 5, label: 'Friday' },
  { idx: 6, label: 'Saturday' },
  { idx: 0, label: 'Sunday' },
]

export function OrgSchedulesPage() {
  const { toast } = useToast()
  const [doctors, setDoctors] = useState<OrgDoctor[]>([])
  const [branches, setBranches] = useState<Branch[]>([])
  const [selectedDoctorId, setSelectedDoctorId] = useState<number>(0)
  const [schedules, setSchedules] = useState<DoctorSchedule[]>([])
  const [exceptions, setExceptions] = useState<ScheduleException[]>([])
  const [loading, setLoading] = useState(true)

  const [schedModalOpen, setSchedModalOpen] = useState(false)
  const [editingSchedule, setEditingSchedule] = useState<DoctorSchedule | null>(null)
  const [branchId, setBranchId] = useState('')
  const [dayOfWeek, setDayOfWeek] = useState('1')
  const [startTime, setStartTime] = useState('09:00')
  const [endTime, setEndTime] = useState('17:00')
  const [slotMins, setSlotMins] = useState('15')
  const [breakStart, setBreakStart] = useState('12:30')
  const [breakEnd, setBreakEnd] = useState('13:30')
  const [formError, setFormError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<DoctorSchedule | null>(null)
  const [deleting, setDeleting] = useState(false)

  const [exModalOpen, setExModalOpen] = useState(false)
  const [exDate, setExDate] = useState(() => new Date().toISOString().slice(0, 10))
  const [exType, setExType] = useState<'leave' | 'holiday' | 'custom_hours' | 'blocked'>('leave')
  const [exStart, setExStart] = useState('')
  const [exEnd, setExEnd] = useState('')
  const [exReason, setExReason] = useState('')

  const loadBase = useCallback(async () => {
    setLoading(true)
    try {
      const [dRes, bRes] = await Promise.all([clinicalApi.listDoctors(), orgApi.listBranches()])
      const docs = dRes.doctors || []
      const brs = bRes.branches || []
      setDoctors(docs)
      setBranches(brs)
      if (docs.length > 0 && selectedDoctorId === 0) setSelectedDoctorId(docs[0].id)
      if (brs.length > 0 && !branchId) setBranchId(String(brs[0].id))
    } finally {
      setLoading(false)
    }
  }, [selectedDoctorId, branchId])

  const loadDoctorScheduleData = useCallback(async (docId: number) => {
    if (!docId) return
    const [sRes, eRes] = await Promise.all([
      clinicalApi.listDoctorSchedules(docId),
      clinicalApi.listExceptions(docId),
    ])
    setSchedules(sRes.schedules || [])
    setExceptions(eRes.exceptions || [])
  }, [])

  useEffect(() => {
    loadBase()
  }, [loadBase])

  useEffect(() => {
    if (selectedDoctorId > 0) loadDoctorScheduleData(selectedDoctorId)
  }, [selectedDoctorId, loadDoctorScheduleData])

  const schedulesByDay = useMemo(() => {
    const map = new Map<number, DoctorSchedule[]>()
    for (const d of ORDERED_DAYS) map.set(d.idx, [])
    for (const s of schedules) {
      const list = map.get(s.day_of_week) || []
      list.push(s)
      map.set(s.day_of_week, list)
    }
    return map
  }, [schedules])

  const handleCreateSchedule = async (e: FormEvent) => {
    e.preventDefault()
    if (!selectedDoctorId || !branchId) return
    setFormError(null)
    if (endTime <= startTime) {
      setFormError('End time must be after start time.')
      return
    }
    if ((breakStart && !breakEnd) || (!breakStart && breakEnd)) {
      setFormError('Provide both break start and break end times, or leave both empty.')
      return
    }
    if (breakStart && breakEnd && (breakEnd <= breakStart || breakStart < startTime || breakEnd > endTime)) {
      setFormError('Break must fall within the shift window.')
      return
    }

    setSaving(true)
    try {
      const breaks =
        breakStart && breakEnd ? [{ start_time: breakStart, end_time: breakEnd, label: 'Break' }] : []
      const payload = {
        branch_id: Number(branchId),
        day_of_week: Number(dayOfWeek),
        start_time: startTime,
        end_time: endTime,
        slot_duration_minutes: Number(slotMins) || 15,
        breaks,
      }
      if (editingSchedule) {
        await clinicalApi.updateDoctorSchedule(editingSchedule.id, payload)
        toast({ title: 'Weekly shift updated', variant: 'success' })
      } else {
        await clinicalApi.createDoctorSchedule(selectedDoctorId, payload)
        toast({ title: 'Weekly shift added', variant: 'success' })
      }
      setSchedModalOpen(false)
      setEditingSchedule(null)
      await loadDoctorScheduleData(selectedDoctorId)
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : 'Failed to create schedule'
      setFormError(msg)
      toast({ title: 'Schedule rejected', description: msg, variant: 'error' })
    } finally {
      setSaving(false)
    }
  }

  const handleDeleteSchedule = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await clinicalApi.deleteSchedule(deleteTarget.id)
      toast({ title: 'Shift removed', variant: 'success' })
      setDeleteTarget(null)
      await loadDoctorScheduleData(selectedDoctorId)
    } catch (err) {
      toast({
        title: 'Failed to delete schedule',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setDeleting(false)
    }
  }

  const handleCreateException = async (e: FormEvent) => {
    e.preventDefault()
    if (!selectedDoctorId) return
    setSaving(true)
    try {
      await clinicalApi.createException(selectedDoctorId, {
        exception_date: exDate,
        type: exType,
        start_time: exStart || undefined,
        end_time: exEnd || undefined,
        reason: exReason,
      })
      toast({ title: 'Schedule exception added', variant: 'success' })
      setExModalOpen(false)
      setExReason('')
      await loadDoctorScheduleData(selectedDoctorId)
    } catch (err) {
      toast({
        title: 'Failed to add exception',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-[var(--text-primary)]">
            Doctor Schedules &amp; Leave
          </h2>
          <p className="text-sm text-[var(--text-secondary)]">
            Configure weekly shifts, break windows, and date-specific leaves or holidays.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <select
            value={selectedDoctorId || ''}
            onChange={(e) => setSelectedDoctorId(Number(e.target.value))}
            aria-label="Select doctor"
            className="h-9 rounded-lg border border-[var(--border-default)] bg-[var(--bg-surface)] px-3 text-sm text-[var(--text-primary)]"
          >
            {doctors.length === 0 && <option value="">No doctors</option>}
            {doctors.map((d) => (
              <option key={d.id} value={d.id}>
                {d.user?.name || `Doctor #${d.id}`} ({d.specialization})
              </option>
            ))}
          </select>
          <Button
            size="sm"
            disabled={!selectedDoctorId}
            leftIcon={<CalendarPlus className="h-3.5 w-3.5" />}
            onClick={() => {
              setEditingSchedule(null)
              setFormError(null)
              setSchedModalOpen(true)
            }}
          >
            Add shift
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={!selectedDoctorId}
            onClick={() => setExModalOpen(true)}
          >
            Add leave / holiday
          </Button>
        </div>
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader title="Weekly Working Calendar" description="Day-wise shifts & break windows (Monday–Sunday)" />
          <div className="divide-y divide-[var(--border-default)]">
            {loading ? (
              <p className="p-5 text-xs text-[var(--text-muted)]">Loading...</p>
            ) : (
              ORDERED_DAYS.map((day) => {
                const dayShifts = schedulesByDay.get(day.idx) || []
                return (
                  <div key={day.idx} className="px-5 py-3.5">
                    <div className="flex items-center justify-between">
                      <span className="text-xs font-semibold uppercase tracking-wide text-[var(--text-secondary)]">
                        {day.label}
                      </span>
                      {dayShifts.length === 0 && (
                        <span className="text-xs text-[var(--text-muted)]">Weekly off</span>
                      )}
                    </div>
                    {dayShifts.length > 0 && (
                      <div className="mt-2 space-y-2">
                        {dayShifts.map((s) => (
                          <div
                            key={s.id}
                            className="flex items-center justify-between gap-3 rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] px-3 py-2"
                          >
                            <div>
                              <div className="flex items-center gap-2">
                                <span className="font-mono-tabular text-xs font-semibold text-[var(--text-primary)]">
                                  {s.start_time} – {s.end_time}
                                </span>
                                <Badge variant="info">{s.branch?.name || `Branch #${s.branch_id}`}</Badge>
                                <span className="text-[11px] text-[var(--text-muted)]">
                                  {s.slot_duration_minutes}m slots
                                </span>
                              </div>
                              {s.breaks && s.breaks.length > 0 && (
                                <p className="mt-0.5 font-mono-tabular text-[11px] text-[var(--text-secondary)]">
                                  Breaks: {s.breaks.map((b) => `${b.start_time}-${b.end_time}`).join(', ')}
                                </p>
                              )}
                            </div>
                            <div className="flex items-center gap-1">
                              <Button
                                size="sm"
                                variant="ghost"
                                aria-label="Edit shift"
                                onClick={() => {
                                  setEditingSchedule(s)
                                  setBranchId(String(s.branch_id))
                                  setDayOfWeek(String(s.day_of_week))
                                  setStartTime(s.start_time)
                                  setEndTime(s.end_time)
                                  setSlotMins(String(s.slot_duration_minutes))
                                  setBreakStart(s.breaks?.[0]?.start_time || '')
                                  setBreakEnd(s.breaks?.[0]?.end_time || '')
                                  setFormError(null)
                                  setSchedModalOpen(true)
                                }}
                              >
                                <Pencil className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
                              </Button>
                              <Button
                                size="sm"
                                variant="ghost"
                                aria-label="Delete shift"
                                onClick={() => setDeleteTarget(s)}
                              >
                                <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                              </Button>
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )
              })
            )}
          </div>
        </Card>

        <Card>
          <CardHeader title="Leaves & Holidays" description="Date-specific exceptions" />
          <div className="divide-y divide-[var(--border-default)]">
            {exceptions.length === 0 ? (
              <p className="p-5 text-xs text-[var(--text-secondary)]">No exceptions recorded.</p>
            ) : (
              exceptions.map((ex) => (
                <div key={ex.id} className="px-5 py-3.5">
                  <div className="flex items-center gap-2">
                    <span className="font-mono-tabular text-sm font-medium text-[var(--text-primary)]">
                      {ex.exception_date}
                    </span>
                    <Badge variant="warning">{ex.type}</Badge>
                  </div>
                  <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
                    {ex.start_time && ex.end_time ? `${ex.start_time} - ${ex.end_time} · ` : 'Full day · '}
                    {ex.reason || 'No reason provided'}
                  </p>
                </div>
              ))
            )}
          </div>
        </Card>
      </div>

      <Modal
        open={schedModalOpen}
        onClose={() => {
          setSchedModalOpen(false)
          setEditingSchedule(null)
        }}
        title={editingSchedule ? 'Edit Weekly Shift' : 'Add Weekly Shift'}
      >
        <form onSubmit={handleCreateSchedule} className="space-y-4">
          <div className="grid grid-cols-2 gap-3">
            <Select label="Branch" value={branchId} onChange={(e) => setBranchId(e.target.value)}>
              {branches.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name}
                </option>
              ))}
            </Select>
            <Select label="Day of week" value={dayOfWeek} onChange={(e) => setDayOfWeek(e.target.value)}>
              {ORDERED_DAYS.map((d) => (
                <option key={d.idx} value={d.idx}>
                  {d.label}
                </option>
              ))}
            </Select>
          </div>
          <div className="grid grid-cols-3 gap-3">
            <Input label="Start (HH:MM)" type="time" value={startTime} onChange={(e) => setStartTime(e.target.value)} required />
            <Input label="End (HH:MM)" type="time" value={endTime} onChange={(e) => setEndTime(e.target.value)} required />
            <Input label="Slot (min)" type="number" min={5} value={slotMins} onChange={(e) => setSlotMins(e.target.value)} required />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Input label="Break start (optional)" type="time" value={breakStart} onChange={(e) => setBreakStart(e.target.value)} />
            <Input label="Break end (optional)" type="time" value={breakEnd} onChange={(e) => setBreakEnd(e.target.value)} />
          </div>
          {formError && (
            <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
              {formError}
            </div>
          )}
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="secondary" onClick={() => setSchedModalOpen(false)}>Cancel</Button>
            <Button type="submit" loading={saving}>Save shift</Button>
          </div>
        </form>
      </Modal>

      <Modal open={exModalOpen} onClose={() => setExModalOpen(false)} title="Add Leave / Holiday">
        <form onSubmit={handleCreateException} className="space-y-4">
          <div className="grid grid-cols-2 gap-3">
            <Input label="Date" type="date" value={exDate} onChange={(e) => setExDate(e.target.value)} required />
            <Select label="Type" value={exType} onChange={(e) => setExType(e.target.value as typeof exType)}>
              <option value="leave">Leave</option>
              <option value="holiday">Public Holiday</option>
              <option value="blocked">Blocked Window</option>
              <option value="custom_hours">Custom Hours</option>
            </Select>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Input label="Start time (optional)" type="time" value={exStart} onChange={(e) => setExStart(e.target.value)} />
            <Input label="End time (optional)" type="time" value={exEnd} onChange={(e) => setExEnd(e.target.value)} />
          </div>
          <Input label="Reason" value={exReason} onChange={(e) => setExReason(e.target.value)} placeholder="Annual leave / Holiday" />
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="secondary" onClick={() => setExModalOpen(false)}>Cancel</Button>
            <Button type="submit" loading={saving}>Save exception</Button>
          </div>
        </form>
      </Modal>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        onConfirm={handleDeleteSchedule}
        loading={deleting}
        title="Delete weekly shift?"
        description={`Remove shift ${deleteTarget?.start_time}–${deleteTarget?.end_time}? Existing confirmed appointments remain intact.`}
        confirmLabel="Delete shift"
      />
    </div>
  )
}
