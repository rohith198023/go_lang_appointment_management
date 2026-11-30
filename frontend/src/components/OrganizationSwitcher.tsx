import { Building2 } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ApiError } from '../api/client'
import { getHomePathForRole, useAuth } from '../contexts/AuthContext'
import { useToast } from '../contexts/ToastContext'

export function OrganizationSwitcher() {
  const { user, memberships, activeOrgId, switchOrganization } = useAuth()
  const { toast } = useToast()
  const navigate = useNavigate()
  const [switching, setSwitching] = useState(false)

  if (memberships.length === 0) return null

  const handleChange = async (orgId: number) => {
    if (!orgId || orgId === activeOrgId) return
    setSwitching(true)
    try {
      await switchOrganization(orgId)
      const next = memberships.find((m) => m.organization_id === orgId)
      toast({
        title: `Switched to ${next?.organization?.name || `Organization #${orgId}`}`,
        variant: 'info',
      })
      navigate(getHomePathForRole(next?.role || null, user?.is_super_admin), { replace: true })
    } catch (err) {
      toast({
        title: 'Unable to switch organization',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setSwitching(false)
    }
  }

  return (
    <div className="border-b border-[var(--border-default)] p-3">
      <label
        htmlFor="org-switcher-select"
        className="mb-1 flex items-center gap-1.5 text-[11px] font-medium text-[var(--text-muted)]"
      >
        <Building2 className="h-3 w-3" />
        Active Organization
      </label>
      <select
        id="org-switcher-select"
        value={activeOrgId || ''}
        disabled={switching}
        onChange={(e) => handleChange(Number(e.target.value))}
        aria-label="Active Organization"
        className="h-8 w-full rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] px-2 text-xs font-medium text-[var(--text-primary)] focus:border-[var(--accent-primary)] focus:outline-none disabled:opacity-60"
      >
        {!activeOrgId && <option value="">Select organization...</option>}
        {memberships.map((m) => (
          <option key={m.organization_id} value={m.organization_id}>
            {m.organization?.name || `Org #${m.organization_id}`} ({m.role.replace(/_/g, ' ')})
          </option>
        ))}
      </select>
    </div>
  )
}
