import { Building2, Search } from 'lucide-react'
import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ApiError } from '../../api/client'
import { Button } from '../../components/ui/Button'
import { Input, Select } from '../../components/ui/Input'
import { useToast } from '../../contexts/ToastContext'
import { AuthLayout } from '../../layouts/AuthLayout'
import { authApi, clinicalApi } from '../../services/apiServices'
import type { Organization } from '../../types'

export function SignupPage() {
  const navigate = useNavigate()
  const { toast } = useToast()

  const [orgs, setOrgs] = useState<Organization[]>([])
  const [orgSearch, setOrgSearch] = useState('')
  const [organizationId, setOrganizationId] = useState('')
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [phone, setPhone] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    clinicalApi
      .listPublicOrganizations()
      .then((res) => {
        const list = res.organizations || []
        setOrgs(list)
        if (list.length > 0) setOrganizationId(String(list[0].id))
      })
      .catch(() => {})
  }, [])

  const filteredOrgs = useMemo(() => {
    const q = orgSearch.trim().toLowerCase()
    if (!q) return orgs
    return orgs.filter(
      (o) => o.name.toLowerCase().includes(q) || o.slug.toLowerCase().includes(q),
    )
  }, [orgs, orgSearch])

  const selectedOrg = useMemo(
    () => orgs.find((o) => String(o.id) === organizationId) || null,
    [orgs, organizationId],
  )

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (!organizationId) {
      setError('Please select a healthcare organization.')
      return
    }
    if (!name.trim() || !email.trim() || password.length < 6) {
      setError('Name, email, and password (min 6 chars) are required.')
      return
    }
    if (password !== confirmPassword) {
      setError('Passwords do not match.')
      return
    }

    setLoading(true)
    try {
      await authApi.register({
        name: name.trim(),
        email: email.trim(),
        phone: phone.trim(),
        password,
        confirm_password: confirmPassword,
        organization_id: Number(organizationId),
      })
      toast({
        title: 'Patient account created',
        description: 'Sign in with your email and password or OTP.',
        variant: 'success',
      })
      navigate('/login')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to complete registration.')
    } finally {
      setLoading(false)
    }
  }

  return (
    <AuthLayout
      title="Create patient account"
      subtitle="One CareQueue account across all your healthcare providers"
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="space-y-2 rounded-lg border border-[var(--border-default)] bg-[var(--bg-subtle)]/40 p-3">
          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input
              type="search"
              value={orgSearch}
              onChange={(e) => setOrgSearch(e.target.value)}
              placeholder="Search hospital or clinic..."
              aria-label="Search organizations"
              className="h-8 w-full rounded-md border border-[var(--border-default)] bg-[var(--bg-surface)] pl-8 pr-2.5 text-xs text-[var(--text-primary)] focus:border-[var(--accent-primary)] focus:outline-none"
            />
          </div>
          <Select
            label="Healthcare organization"
            value={organizationId}
            onChange={(e) => setOrganizationId(e.target.value)}
            required
          >
            {filteredOrgs.length === 0 && <option value="">No matching organizations</option>}
            {filteredOrgs.map((o) => (
              <option key={o.id} value={o.id}>
                {o.name} ({o.branches?.length || 1} branch · {o.timezone})
              </option>
            ))}
          </Select>
          {selectedOrg && (
            <p className="flex items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
              <Building2 className="h-3 w-3 shrink-0" />
              <span>
                Enrolling at <strong>{selectedOrg.name}</strong>
              </span>
            </p>
          )}
        </div>

        <Input label="Full name" value={name} onChange={(e) => setName(e.target.value)} required />
        <Input
          label="Email address"
          type="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          required
        />
        <Input
          label="Phone number"
          type="tel"
          value={phone}
          onChange={(e) => setPhone(e.target.value)}
        />
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Input
            label="Password"
            type="password"
            placeholder="Min 6 characters"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
          <Input
            label="Confirm password"
            type="password"
            placeholder="Re-enter password"
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            required
          />
        </div>

        {error && (
          <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
            {error}
          </div>
        )}

        <Button type="submit" loading={loading} className="w-full">
          Create account
        </Button>
      </form>
      <p className="mt-5 text-center text-xs text-[var(--text-secondary)]">
        Already have an account?{' '}
        <Link to="/login" className="font-medium text-[var(--accent-text)] hover:underline">
          Sign in
        </Link>
      </p>
    </AuthLayout>
  )
}
