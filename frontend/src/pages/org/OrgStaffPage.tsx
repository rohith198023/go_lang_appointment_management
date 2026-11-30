import { UserPlus, Users } from 'lucide-react'
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { ApiError } from '../../api/client'
import { Badge, StatusBadge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { DataTable, type Column } from '../../components/ui/DataTable'
import { Input, Select } from '../../components/ui/Input'
import { Modal } from '../../components/ui/Modal'
import { useToast } from '../../contexts/ToastContext'
import { orgApi } from '../../services/apiServices'
import type { Branch, Department, OrganizationMembership, OrgRole } from '../../types'

export function OrgStaffPage() {
  const { toast } = useToast()
  const [members, setMembers] = useState<OrganizationMembership[]>([])
  const [branches, setBranches] = useState<Branch[]>([])
  const [departments, setDepartments] = useState<Department[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [addOpen, setAddOpen] = useState(false)
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [phone, setPhone] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState<OrgRole>('doctor')
  const [branchId, setBranchId] = useState('')
  const [departmentId, setDepartmentId] = useState('')
  const [specialization, setSpecialization] = useState('General Medicine')
  const [avgMins, setAvgMins] = useState('15')
  const [saving, setSaving] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [mRes, bRes, dRes] = await Promise.all([
        orgApi.listMembers(),
        orgApi.listBranches(),
        orgApi.listDepartments(),
      ])
      setMembers(mRes.members || [])
      const bList = bRes.branches || []
      setBranches(bList)
      if (bList.length > 0 && !branchId) setBranchId(String(bList[0].id))
      setDepartments(dRes.departments || [])
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load staff.')
    } finally {
      setLoading(false)
    }
  }, [branchId])

  useEffect(() => {
    load()
  }, [load])

  const handleAddMember = async (e: FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      await orgApi.addMember({
        name: name.trim(),
        email: email.trim(),
        phone: phone.trim(),
        password,
        role,
        branch_id: branchId ? Number(branchId) : undefined,
        department_id: departmentId ? Number(departmentId) : undefined,
        specialization: role === 'doctor' ? specialization.trim() : undefined,
        avg_consult_minutes: role === 'doctor' ? Number(avgMins) || 15 : undefined,
      })
      toast({ title: 'Member added to organization', variant: 'success' })
      setAddOpen(false)
      setName('')
      setEmail('')
      setPhone('')
      setPassword('')
      await load()
    } catch (err) {
      toast({
        title: 'Failed to add member',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setSaving(false)
    }
  }

  const toggleMemberStatus = async (m: OrganizationMembership) => {
    const next = m.status === 'active' ? 'inactive' : 'active'
    try {
      await orgApi.updateMember(m.id, { status: next })
      toast({ title: `Member ${next}`, variant: 'success' })
      await load()
    } catch (err) {
      toast({
        title: 'Failed to update member',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    }
  }

  const columns: Column<OrganizationMembership>[] = [
    {
      key: 'user',
      header: 'Member',
      render: (m) => (
        <div>
          <p className="font-medium text-[var(--text-primary)]">{m.user?.name || `User #${m.user_id}`}</p>
          <p className="text-xs text-[var(--text-secondary)]">{m.user?.email}</p>
        </div>
      ),
    },
    {
      key: 'role',
      header: 'Role',
      render: (m) => <Badge variant="info">{m.role}</Badge>,
    },
    {
      key: 'branch',
      header: 'Branch',
      render: (m) => (
        <span className="text-xs text-[var(--text-secondary)]">{m.branch?.name || 'All / Global'}</span>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      render: (m) => <StatusBadge status={m.status} />,
    },
    {
      key: 'actions',
      header: '',
      className: 'text-right',
      render: (m) =>
        m.role !== 'org_owner' && (
          <Button size="sm" variant="secondary" onClick={() => toggleMemberStatus(m)}>
            {m.status === 'active' ? 'Deactivate' : 'Activate'}
          </Button>
        ),
    },
  ]

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-[var(--text-primary)]">Staff &amp; Members</h2>
          <p className="text-sm text-[var(--text-secondary)]">
            Add doctors, receptionists, and admins scoped to your organization.
          </p>
        </div>
        <Button size="sm" leftIcon={<UserPlus className="h-3.5 w-3.5" />} onClick={() => setAddOpen(true)}>
          Add member
        </Button>
      </div>

      <DataTable
        data={members}
        columns={columns}
        keyExtractor={(m) => m.id}
        loading={loading}
        error={error}
        onRetry={load}
        searchPlaceholder="Search members by name or email..."
        searchFilter={(m, q) =>
          (m.user?.name || '').toLowerCase().includes(q) ||
          (m.user?.email || '').toLowerCase().includes(q)
        }
        filterOptions={[
          { label: 'Org Owner', value: 'org_owner' },
          { label: 'Org Admin', value: 'org_admin' },
          { label: 'Receptionist', value: 'receptionist' },
          { label: 'Doctor', value: 'doctor' },
          { label: 'Patient', value: 'patient' },
        ]}
        statusFilter={(m, val) => m.role === val}
        emptyIcon={<Users className="h-5 w-5" />}
        emptyTitle="No members found"
        emptyDescription="Add doctors or staff to start operating your clinic."
      />

      <Modal open={addOpen} onClose={() => setAddOpen(false)} title="Add Organization Member">
        <form onSubmit={handleAddMember} className="space-y-4">
          <Select label="Role" value={role} onChange={(e) => setRole(e.target.value as OrgRole)}>
            <option value="doctor">Doctor</option>
            <option value="receptionist">Receptionist</option>
            <option value="org_admin">Organization Admin</option>
            <option value="patient">Patient</option>
          </Select>
          <Input label="Full name" value={name} onChange={(e) => setName(e.target.value)} required />
          <Input label="Email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
          <div className="grid grid-cols-2 gap-3">
            <Input label="Phone" value={phone} onChange={(e) => setPhone(e.target.value)} />
            <Input
              label="Password (for new user)"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Select label="Branch" value={branchId} onChange={(e) => setBranchId(e.target.value)}>
              <option value="">Default / None</option>
              {branches.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name}
                </option>
              ))}
            </Select>
            {role === 'doctor' && (
              <Select label="Department" value={departmentId} onChange={(e) => setDepartmentId(e.target.value)}>
                <option value="">None</option>
                {departments.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.name}
                  </option>
                ))}
              </Select>
            )}
          </div>
          {role === 'doctor' && (
            <div className="grid grid-cols-2 gap-3">
              <Input
                label="Specialization"
                value={specialization}
                onChange={(e) => setSpecialization(e.target.value)}
                required
              />
              <Input
                label="Avg consult (min)"
                type="number"
                min={5}
                value={avgMins}
                onChange={(e) => setAvgMins(e.target.value)}
                required
              />
            </div>
          )}
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="secondary" onClick={() => setAddOpen(false)}>
              Cancel
            </Button>
            <Button type="submit" loading={saving}>
              Add member
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  )
}
