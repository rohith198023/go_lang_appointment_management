import { useState, type FormEvent } from 'react'
import { ApiError } from '../api/client'
import { Button } from '../components/ui/Button'
import { Card, CardHeader } from '../components/ui/Card'
import { Input } from '../components/ui/Input'
import { useAuth } from '../contexts/AuthContext'
import { useToast } from '../contexts/ToastContext'
import { authApi } from '../services/apiServices'

export function ProfilePage() {
  const { user, refreshSession } = useAuth()
  const { toast } = useToast()

  const [name, setName] = useState(user?.name || '')
  const [phone, setPhone] = useState(user?.phone || '')
  const [saving, setSaving] = useState(false)

  const handleSave = async (e: FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      await authApi.updateProfile({ name: name.trim(), phone: phone.trim() })
      await refreshSession()
      toast({ title: 'Profile updated', variant: 'success' })
    } catch (err) {
      toast({
        title: 'Update failed',
        description: err instanceof ApiError ? err.message : undefined,
        variant: 'error',
      })
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="max-w-xl space-y-6">
      <Card>
        <CardHeader title="Account Profile" description="Manage your global CareQueue identity" />
        <form onSubmit={handleSave} className="space-y-4 p-5">
          <Input label="Full name" value={name} onChange={(e) => setName(e.target.value)} required />
          <Input label="Email" value={user?.email || ''} disabled hint="Primary login email" />
          <Input label="Phone" value={phone} onChange={(e) => setPhone(e.target.value)} />
          <div className="flex justify-end">
            <Button type="submit" loading={saving}>Save changes</Button>
          </div>
        </form>
      </Card>
    </div>
  )
}
