import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { CheckCircle2, XCircle } from 'lucide-react'
import { AuthShell } from './AuthShell'
import { api, ApiError } from '@/lib/api'
import { Spinner } from '@/components/ui'
import { t } from '@/i18n'

export function VerifyEmail() {
  const [params] = useSearchParams()
  const token = params.get('token') ?? ''
  const [state, setState] = useState<'pending' | 'ok' | 'error'>('pending')
  const [message, setMessage] = useState('')
  const attempted = useRef(false)

  useEffect(() => {
    if (!token) {
      setState('error')
      setMessage(t('Doğrulama bağlantısı eksik.'))
      return
    }
    // A verification token is single use, so React's development double-mount
    // must not consume it twice.
    if (attempted.current) return
    attempted.current = true

    api
      .post('/auth/verify-email', { token }, { anonymous: true })
      .then(() => setState('ok'))
      .catch((caught) => {
        setState('error')
        setMessage(caught instanceof ApiError ? caught.message : t('Doğrulama başarısız'))
      })
  }, [token])

  return (
    <AuthShell title={t('E-posta doğrulama')}>
      {state === 'pending' && (
        <div className="flex items-center gap-3">
          <Spinner />
          <p className="muted-text text-sm">{t('Doğrulanıyor…')}</p>
        </div>
      )}
      {state === 'ok' && (
        <div className="space-y-4">
          <div className="flex items-center gap-3 rounded-lg bg-[var(--success-bg)] p-4">
            <CheckCircle2 className="size-5 text-[var(--success)]" />
            <p className="text-sm font-medium">{t('E-posta adresiniz doğrulandı.')}</p>
          </div>
          <Link to="/login" className="font-medium text-[var(--primary)] hover:underline">
            {t('Giriş yapın →')}</Link>
        </div>
      )}
      {state === 'error' && (
        <div className="space-y-4">
          <div className="flex items-center gap-3 rounded-lg bg-[var(--danger-bg)] p-4">
            <XCircle className="size-5 text-[var(--danger)]" />
            <p className="text-sm">{message}</p>
          </div>
          <Link to="/login" className="font-medium text-[var(--primary)] hover:underline">
            {t('← Giriş ekranına dön')}</Link>
        </div>
      )}
    </AuthShell>
  )
}
