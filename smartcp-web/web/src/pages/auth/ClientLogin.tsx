import { useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { ShieldCheck } from 'lucide-react'
import { AuthShell, useBootstrap } from './AuthShell'
import { useAuth } from '@/hooks/useAuth'
import { ApiError } from '@/lib/api'
import { Button, Field, Input } from '@/components/ui'

export function ClientLogin() {
  const { login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const { data: bootstrap } = useBootstrap()

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [challenge, setChallenge] = useState<string | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setError('')
    setLoading(true)
    try {
      const result = await login('client', email, password, code, challenge ?? undefined)
      if (result.requires_2fa) {
        setChallenge(result.challenge ?? null)
        setLoading(false)
        return
      }
      const from = (location.state as { from?: string } | null)?.from
      navigate(from ?? '/panel', { replace: true })
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : 'Giriş yapılamadı')
      setLoading(false)
    }
  }

  return (
    <AuthShell
      title={challenge ? 'İki adımlı doğrulama' : 'Müşteri paneline giriş'}
      description={
        challenge
          ? 'Doğrulama uygulamanızdaki 6 haneli kodu girin.'
          : 'Hizmetlerinizi yönetmek için hesabınıza giriş yapın.'
      }
      footer={
        !challenge && (
          <p className="muted-text">
            Hesabınız yok mu?{' '}
            {bootstrap?.registration_open ? (
              <Link to="/register" className="font-medium text-[var(--primary)] hover:underline">
                Ücretsiz kayıt olun
              </Link>
            ) : (
              <span>Kayıtlar şu anda kapalı.</span>
            )}
          </p>
        )
      }
    >
      <form onSubmit={submit} className="space-y-4" noValidate>
        {error && (
          <div
            role="alert"
            className="rounded-lg border border-[var(--danger)]/30 bg-[var(--danger-bg)] px-3 py-2.5 text-sm text-[var(--danger)]"
          >
            {error}
          </div>
        )}

        {challenge ? (
          <Field label="Doğrulama kodu" htmlFor="code" required>
            <Input
              id="code"
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={9}
              required
              autoFocus
              value={code}
              onChange={(event) => setCode(event.target.value)}
              className="text-center font-mono text-lg tracking-[0.4em]"
            />
          </Field>
        ) : (
          <>
            <Field label="E-posta adresi" htmlFor="email" required>
              <Input
                id="email"
                type="email"
                autoComplete="email"
                required
                autoFocus
                value={email}
                onChange={(event) => setEmail(event.target.value)}
              />
            </Field>
            <Field label="Şifre" htmlFor="password" required>
              <Input
                id="password"
                type="password"
                autoComplete="current-password"
                required
                value={password}
                onChange={(event) => setPassword(event.target.value)}
              />
            </Field>
            <div className="flex justify-end">
              <Link to="/forgot-password" className="text-sm text-[var(--primary)] hover:underline">
                Şifremi unuttum
              </Link>
            </div>
          </>
        )}

        <Button type="submit" loading={loading} className="w-full justify-center" size="lg">
          {challenge ? (
            <>
              <ShieldCheck className="size-4" />
              Doğrula
            </>
          ) : (
            'Giriş yap'
          )}
        </Button>
      </form>
    </AuthShell>
  )
}
