import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ApiError } from '../../api/client'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { useToast } from '../../contexts/ToastContext'
import { AuthLayout } from '../../layouts/AuthLayout'
import { platformApi } from '../../services/apiServices'

export function RegisterOrgPage() {
  const navigate = useNavigate()
  const { toast } = useToast()

  const [orgName, setOrgName] = useState('')
  const [branchName, setBranchName] = useState('Main Branch')
  const [timezone, setTimezone] = useState('UTC')
  const [ownerName, setOwnerName] = useState('')
  const [ownerEmail, setOwnerEmail] = useState('')
  const [ownerPassword, setOwnerPassword] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (!orgName.trim() || !ownerName.trim() || !ownerEmail.trim() || ownerPassword.length < 6) {
      setError('All organization and owner fields are required (min 6 char password).')
      return
    }
    setLoading(true)
    try {
      await platformApi.registerOrganization({
        organization_name: orgName.trim(),
        branch_name: branchName.trim() || 'Main Branch',
        timezone: timezone.trim() || 'UTC',
        owner_name: ownerName.trim(),
        owner_email: ownerEmail.trim(),
        owner_password: ownerPassword,
      })
      toast({
        title: 'Organization registered',
        description: 'Sign in with your owner credentials to configure your clinic.',
        variant: 'success',
      })
      navigate('/login')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Organization registration failed.')
    } finally {
      setLoading(false)
    }
  }

  return (
    <AuthLayout
      title="Register Healthcare Organization"
      subtitle="Launch an isolated clinic or hospital workspace"
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <Input
          label="Organization / Clinic name"
          placeholder="Sunrise Medical Center"
          value={orgName}
          onChange={(e) => setOrgName(e.target.value)}
          required
        />
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Input
            label="Primary branch"
            value={branchName}
            onChange={(e) => setBranchName(e.target.value)}
            required
          />
          <Input
            label="Timezone"
            value={timezone}
            onChange={(e) => setTimezone(e.target.value)}
            placeholder="UTC"
          />
        </div>
        <Input
          label="Owner full name"
          value={ownerName}
          onChange={(e) => setOwnerName(e.target.value)}
          required
        />
        <Input
          label="Owner email"
          type="email"
          value={ownerEmail}
          onChange={(e) => setOwnerEmail(e.target.value)}
          required
        />
        <Input
          label="Owner password"
          type="password"
          placeholder="Minimum 6 characters"
          value={ownerPassword}
          onChange={(e) => setOwnerPassword(e.target.value)}
          required
        />
        {error && (
          <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
            {error}
          </div>
        )}
        <Button type="submit" loading={loading} className="w-full">
          Create organization
        </Button>
      </form>
      <p className="mt-5 text-center text-xs text-[var(--text-secondary)]">
        Already registered?{' '}
        <Link to="/login" className="font-medium text-[var(--accent-text)] hover:underline">
          Sign in
        </Link>
      </p>
    </AuthLayout>
  )
}
