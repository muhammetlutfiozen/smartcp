import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { ShieldCheck } from 'lucide-react'
import { AuthShell } from './AuthShell'
import { useAuth } from '@/hooks/useAuth'
import { ApiError } from '@/lib/api'
import { Button, Field, Input } from '@/components/ui'
import { t } from '@/i18n'

export function AdminLogin() {
  const { login } = useAuth()
  const navigate = useNavigate()

  const [identity, setIdentity] = useState('')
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
      const result = await login('admin', identity, password, code, challenge ?? undefined)
      if (result.requires_2fa) {
        setChallenge(result.challenge ?? null)
        setLoading(false)
        return
      }
      navigate('/admin', { replace: true })
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : t('Giriş yapılamadı'))
      setLoading(false)
    }
  }

  return (
    <AuthShell
      title={challenge ? t('İki adımlı doğrulama') : t('Yönetim paneli')}
      description={
        challenge
          ? t('Doğrulama uygulamanızdaki 6 haneli kodu girin.')
          : t('Yetkili personel girişi.')
      }
      highlight={{
        heading: t('Tüm operasyonunuz tek yerden yönetilir.'),
        points: [
          'Müşteri, hizmet ve alan adı yönetimi',
          'Otomatik faturalama ve tahsilat',
          'Sunucu modülleri ile tek tıkla sağlama',
          'Detaylı finans ve büyüme raporları',
        ],
      }}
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
          <Field label={t('Doğrulama kodu')} htmlFor="admin-code" required>
            <Input
              id="admin-code"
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
            <Field label={t('Kullanıcı adı veya e-posta')} htmlFor="identity" required>
              <Input
                id="identity"
                autoComplete="username"
                required
                autoFocus
                value={identity}
                onChange={(event) => setIdentity(event.target.value)}
              />
            </Field>
            <Field label={t('Şifre')} htmlFor="admin-password" required>
              <Input
                id="admin-password"
                type="password"
                autoComplete="current-password"
                required
                value={password}
                onChange={(event) => setPassword(event.target.value)}
              />
            </Field>
          </>
        )}

        <Button type="submit" loading={loading} className="w-full justify-center" size="lg">
          {challenge ? (
            <>
              <ShieldCheck className="size-4" />
              {t('Doğrula')}</>
          ) : (
            t('Giriş yap')
          )}
        </Button>
      </form>
    </AuthShell>
  )
}
