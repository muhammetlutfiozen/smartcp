import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { MailCheck } from 'lucide-react'
import { AuthShell } from './AuthShell'
import { api } from '@/lib/api'
import { Button, Field, Input } from '@/components/ui'
import { t } from '@/i18n'

export function ForgotPassword() {
  const [email, setEmail] = useState('')
  const [sent, setSent] = useState(false)
  const [loading, setLoading] = useState(false)

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setLoading(true)
    // The response is intentionally identical whether or not the address
    // exists, so this screen never reveals who has an account.
    try {
      await api.post('/auth/forgot-password', { email }, { anonymous: true })
    } catch {
      /* ignore */
    }
    setSent(true)
    setLoading(false)
  }

  return (
    <AuthShell
      title={t('Şifrenizi mi unuttunuz?')}
      description={t('E-posta adresinizi girin, sıfırlama bağlantısı gönderelim.')}
      footer={
        <Link to="/login" className="font-medium text-[var(--primary)] hover:underline">
          {t('← Giriş ekranına dön')}</Link>
      }
    >
      {sent ? (
        <div className="rounded-lg border border-[var(--border)] bg-[var(--success-bg)] p-4">
          <MailCheck className="mb-2 size-5 text-[var(--success)]" />
          <p className="text-sm font-medium">{t('Bağlantı gönderildi')}</p>
          <p className="muted-text mt-1 text-sm">
            {t('Kayıtlı bir hesap varsa')}{' '}<strong>{email}</strong> {t('adresine sıfırlama bağlantısı gönderdik. Bağlantı 2 saat geçerlidir.')}</p>
        </div>
      ) : (
        <form onSubmit={submit} className="space-y-4" noValidate>
          <Field label={t('E-posta adresi')} htmlFor="email" required>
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
          <Button type="submit" loading={loading} className="w-full justify-center" size="lg">
            {t('Sıfırlama bağlantısı gönder')}</Button>
        </form>
      )}
    </AuthShell>
  )
}
