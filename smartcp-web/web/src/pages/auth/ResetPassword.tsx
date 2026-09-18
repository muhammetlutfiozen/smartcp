import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { AuthShell } from './AuthShell'
import { api, ApiError } from '@/lib/api'
import { Button, Field, Input, useToast } from '@/components/ui'

export function ResetPassword() {
  const [params] = useSearchParams()
  const token = params.get('token') ?? ''
  const navigate = useNavigate()
  const toast = useToast()

  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (password !== confirm) {
      setError('Şifreler eşleşmiyor')
      return
    }
    setError('')
    setLoading(true)
    try {
      await api.post('/auth/reset-password', { token, password }, { anonymous: true })
      toast.success('Şifreniz güncellendi', 'Yeni şifrenizle giriş yapabilirsiniz.')
      navigate('/login', { replace: true })
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : 'Şifre güncellenemedi')
      setLoading(false)
    }
  }

  if (!token) {
    return (
      <AuthShell title="Geçersiz bağlantı" description="Sıfırlama bağlantısı eksik veya hatalı.">
        <Link to="/forgot-password" className="font-medium text-[var(--primary)] hover:underline">
          Yeni bağlantı isteyin
        </Link>
      </AuthShell>
    )
  }

  return (
    <AuthShell title="Yeni şifre belirleyin" description="Hesabınız için yeni bir şifre seçin.">
      <form onSubmit={submit} className="space-y-4" noValidate>
        {error && (
          <div
            role="alert"
            className="rounded-lg border border-[var(--danger)]/30 bg-[var(--danger-bg)] px-3 py-2.5 text-sm text-[var(--danger)]"
          >
            {error}
          </div>
        )}
        <Field label="Yeni şifre" htmlFor="password" required hint="En az 8 karakter.">
          <Input
            id="password"
            type="password"
            autoComplete="new-password"
            minLength={8}
            required
            autoFocus
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
        </Field>
        <Field label="Yeni şifre (tekrar)" htmlFor="confirm" required>
          <Input
            id="confirm"
            type="password"
            autoComplete="new-password"
            minLength={8}
            required
            value={confirm}
            onChange={(event) => setConfirm(event.target.value)}
          />
        </Field>
        <Button type="submit" loading={loading} className="w-full justify-center" size="lg">
          Şifreyi güncelle
        </Button>
      </form>
    </AuthShell>
  )
}
