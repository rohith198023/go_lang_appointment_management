import { Plus } from 'lucide-react'
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { ApiError } from '../../api/client'
import { StatusBadge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Card, CardHeader } from '../../components/ui/Card'
import { Input } from '../../components/ui/Input'
import { useToast } from '../../contexts/ToastContext'
import { orgApi } from '../../services/apiServices'
import type { Branch, Department, Organization } from '../../types'

export function OrgBranchesPage() {
  const { toast } = useToast()
  const [org, setOrg] = useState<Organization | null>(null)
  const [branches, setBranches] = useState<Branch[]>([])
  const [departments, setDepartments] = useState<Department[]>([])

  const [orgName, setOrgName] = useState('')
  const [timezone, setTimezone] = useState('UTC')
  const [bookingCutoff, setBookingCutoff] = useState('30')
  const [cancelCutoff, setCancelCutoff] = useState('60')
  const [autoConfirm, setAutoConfirm] = useState(true)
  const [savingPolicy, setSavingPolicy] = useState(false)

  const [branchName, setBranchName] = useState('')
  const [branchAddress, setBranchAddress] = useState('')
  const [deptName, setDeptName] = useState('')

  const load = useCallback(async () => {
    const [sRes, bRes, dRes] = await Promise.all([
      orgApi.getSettings(),
      orgApi.listBranches(),
      orgApi.listDepartments(),
    ])
    const o = sRes.organization
    setOrg(o)
    setOrgName(o.name)
    setTimezone(o.timezone)
    setBookingCutoff(String(o.booking_cutoff_minutes))
    setCancelCutoff(String(o.cancel_cutoff_minutes))
    setAutoConfirm(o.auto_confirm_appointments)
    setBranches(bRes.branches || [])
    setDepartments(dRes.departments || [])
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const handleSavePolicy = async (e: FormEvent) => {
    e.preventDefault()
    setSavingPolicy(true)
    try {
      await orgApi.updateSettings({
        name: orgName.trim(),
        timezone: timezone.trim(),
        booking_cutoff_minutes: Number(bookingCutoff) || 0,
        cancel_cutoff_minutes: Number(cancelCutoff) || 0,
        auto_confirm_appointments: autoConfirm,
      })
      toast({ title: 'Organization settings updated', variant: 'success' })
      await load()
    } catch (err) {
      toast({
        title: 'Failed to save settings',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setSavingPolicy(false)
    }
  }

  const handleAddBranch = async (e: FormEvent) => {
    e.preventDefault()
    if (!branchName.trim()) return
    try {
      await orgApi.createBranch({ name: branchName.trim(), address: branchAddress.trim() })
      setBranchName('')
      setBranchAddress('')
      toast({ title: 'Branch created', variant: 'success' })
      await load()
    } catch (err) {
      toast({ title: 'Failed', description: err instanceof ApiError ? err.message : undefined, variant: 'error' })
    }
  }

  const handleAddDept = async (e: FormEvent) => {
    e.preventDefault()
    if (!deptName.trim()) return
    try {
      await orgApi.createDepartment({ name: deptName.trim() })
      setDeptName('')
      toast({ title: 'Department created', variant: 'success' })
      await load()
    } catch (err) {
      toast({ title: 'Failed', description: err instanceof ApiError ? err.message : undefined, variant: 'error' })
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-[var(--text-primary)]">
          Branches, Departments &amp; Booking Policies
        </h2>
        <p className="text-sm text-[var(--text-secondary)]">
          Configure {org?.name || 'organization'} locations and appointment rules.
        </p>
      </div>

      <Card>
        <CardHeader title="Booking & Cancellation Policies" />
        <form onSubmit={handleSavePolicy} className="grid gap-4 p-5 sm:grid-cols-2">
          <Input label="Organization name" value={orgName} onChange={(e) => setOrgName(e.target.value)} required />
          <Input label="Default timezone" value={timezone} onChange={(e) => setTimezone(e.target.value)} required />
          <Input
            label="Booking cutoff (minutes before slot)"
            type="number"
            min={0}
            value={bookingCutoff}
            onChange={(e) => setBookingCutoff(e.target.value)}
          />
          <Input
            label="Cancel cutoff (minutes before slot)"
            type="number"
            min={0}
            value={cancelCutoff}
            onChange={(e) => setCancelCutoff(e.target.value)}
          />
          <label className="flex items-center gap-2 text-sm text-[var(--text-primary)] sm:col-span-2">
            <input
              type="checkbox"
              checked={autoConfirm}
              onChange={(e) => setAutoConfirm(e.target.checked)}
              className="h-4 w-4 rounded border-[var(--border-default)]"
            />
            Auto-confirm patient bookings immediately
          </label>
          <div className="sm:col-span-2 flex justify-end">
            <Button type="submit" loading={savingPolicy}>Save policies</Button>
          </div>
        </form>
      </Card>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader title="Branches" />
          <div className="space-y-4 p-5">
            <form onSubmit={handleAddBranch} className="flex flex-wrap gap-2">
              <div className="flex-1 min-w-[140px]">
                <Input placeholder="Branch name" value={branchName} onChange={(e) => setBranchName(e.target.value)} />
              </div>
              <div className="flex-1 min-w-[140px]">
                <Input placeholder="Address" value={branchAddress} onChange={(e) => setBranchAddress(e.target.value)} />
              </div>
              <Button type="submit" size="md" leftIcon={<Plus className="h-3.5 w-3.5" />}>Add</Button>
            </form>
            <div className="divide-y divide-[var(--border-default)]">
              {branches.map((b) => (
                <div key={b.id} className="flex items-center justify-between py-2.5">
                  <div>
                    <p className="text-sm font-medium text-[var(--text-primary)]">{b.name}</p>
                    <p className="text-xs text-[var(--text-secondary)]">{b.address || 'No address'}</p>
                  </div>
                  <StatusBadge status={b.is_active ? 'active' : 'inactive'} />
                </div>
              ))}
            </div>
          </div>
        </Card>

        <Card>
          <CardHeader title="Departments" />
          <div className="space-y-4 p-5">
            <form onSubmit={handleAddDept} className="flex gap-2">
              <div className="flex-1">
                <Input placeholder="e.g. Cardiology" value={deptName} onChange={(e) => setDeptName(e.target.value)} />
              </div>
              <Button type="submit" size="md" leftIcon={<Plus className="h-3.5 w-3.5" />}>Add</Button>
            </form>
            <div className="divide-y divide-[var(--border-default)]">
              {departments.length === 0 ? (
                <p className="py-2 text-xs text-[var(--text-secondary)]">No departments added yet.</p>
              ) : (
                departments.map((d) => (
                  <div key={d.id} className="py-2.5 text-sm font-medium text-[var(--text-primary)]">
                    {d.name}
                  </div>
                ))
              )}
            </div>
          </div>
        </Card>
      </div>
    </div>
  )
}
