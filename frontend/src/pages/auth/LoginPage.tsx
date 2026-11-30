import { ArrowLeft, KeyRound, MailCheck } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ApiError } from '../../api/client'
import { OtpInput } from '../../components/OtpInput'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { getPostLoginPath, useAuth } from '../../contexts/AuthContext'
import { useToast } from '../../contexts/ToastContext'
import { AuthLayout } from '../../layouts/AuthLayout'
import { authApi } from '../../services/apiServices'

export function LoginPage() {
  const navigate = useNavigate()
  const { applySession } = useAuth()
  const { toast } = useToast()

  const [mode, setMode] = useState<'password' | 'otp'>('password')
  const [otpStep, setOtpStep] = useState<'email' | 'code'>('email')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [otp, setOtp] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const handlePasswordLogin = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (!email.trim() || !password) {
      setError('Email and password are required.')
      return
    }
    setLoading(true)
    try {
      const res = await authApi.login({ email: email.trim(), password })
      applySession(res)
      toast({ title: `Welcome back, ${res.user.name}`, variant: 'success' })
      navigate(getPostLoginPath(res), { replace: true })
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Unable to sign in.')
    } finally {
      setLoading(false)
    }
  }

  const handleRequestOtp = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (!email.trim()) {
      setError('Email is required.')
      return
    }
    setLoading(true)
    try {
      await authApi.requestOtp(email.trim())
      setOtpStep('code')
      setOtp('')
      toast({ title: 'Verification code sent', description: `Check ${email.trim()}`, variant: 'info' })
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to request OTP.')
    } finally {
      setLoading(false)
    }
  }

  const handleVerifyOtp = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (otp.trim().length !== 5) {
      setError('Enter the 5-digit verification code.')
      return
    }
    setLoading(true)
    try {
      const res = await authApi.verifyOtp(email.trim(), otp.trim())
      applySession(res)
      toast({ title: `Welcome back, ${res.user.name}`, variant: 'success' })
      navigate(getPostLoginPath(res), { replace: true })
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Invalid or expired OTP.')
    } finally {
      setLoading(false)
    }
  }

  return (
    <AuthLayout
      title="Sign in to CareQueue"
      subtitle="Multi-tenant healthcare appointment & queue platform"
    >
      <div className="mb-5 grid grid-cols-2 gap-1.5 rounded-lg bg-[var(--bg-subtle)] p-1">
        <button
          type="button"
          onClick={() => {
            setMode('password')
            setError(null)
          }}
          className={`flex items-center justify-center gap-1.5 rounded-md py-1.5 text-xs font-medium transition-all ${
            mode === 'password'
              ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-xs)]'
              : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
          }`}
        >
          <KeyRound className="h-3.5 w-3.5" />
          Password
        </button>
        <button
          type="button"
          onClick={() => {
            setMode('otp')
            setOtpStep('email')
            setError(null)
          }}
          className={`flex items-center justify-center gap-1.5 rounded-md py-1.5 text-xs font-medium transition-all ${
            mode === 'otp'
              ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-xs)]'
              : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
          }`}
        >
          <MailCheck className="h-3.5 w-3.5" />
          Email OTP
        </button>
      </div>

      {mode === 'password' ? (
        <form onSubmit={handlePasswordLogin} className="space-y-4">
          <Input
            label="Email address"
            type="email"
            autoComplete="email"
            placeholder="name@clinic.com"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
          />
          <Input
            label="Password"
            type="password"
            autoComplete="current-password"
            placeholder="••••••••"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
          {error && (
            <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
              {error}
            </div>
          )}
          <Button type="submit" loading={loading} className="w-full">
            Sign in
          </Button>
        </form>
      ) : otpStep === 'email' ? (
        <form onSubmit={handleRequestOtp} className="space-y-4">
          <Input
            label="Email address"
            type="email"
            placeholder="name@clinic.com"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
          />
          {error && (
            <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
              {error}
            </div>
          )}
          <Button type="submit" loading={loading} className="w-full">
            Send 5-digit code
          </Button>
        </form>
      ) : (
        <form onSubmit={handleVerifyOtp} className="space-y-4">
          <p className="text-xs text-[var(--text-secondary)]">
            Enter the 5-digit code sent to <strong className="text-[var(--text-primary)]">{email}</strong>
          </p>
          <OtpInput value={otp} onChange={setOtp} disabled={loading} error={error || undefined} />
          <Button type="submit" loading={loading} className="w-full">
            Verify &amp; Sign in
          </Button>
          <button
            type="button"
            onClick={() => setOtpStep('email')}
            className="inline-flex items-center gap-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            Change email
          </button>
        </form>
      )}

      <div className="mt-5 space-y-2 border-t border-[var(--border-default)] pt-4 text-center text-xs text-[var(--text-secondary)]">
        <p>
          New patient?{' '}
          <Link to="/signup" className="font-medium text-[var(--accent-text)] hover:underline">
            Create patient account
          </Link>
        </p>
        <p>
          Healthcare provider?{' '}
          <Link
            to="/register-organization"
            className="font-medium text-[var(--accent-text)] hover:underline"
          >
            Register an organization
          </Link>
        </p>
      </div>
    </AuthLayout>
  )
}
