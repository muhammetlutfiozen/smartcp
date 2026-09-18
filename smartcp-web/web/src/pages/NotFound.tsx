import { Link } from 'react-router-dom'
import { Button } from '@/components/ui'
import { t } from '@/i18n'

export default function NotFound() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center px-6 text-center">
      <p className="font-mono text-sm tracking-[0.2em] text-[var(--primary)] uppercase">404</p>
      <h1 className="mt-3 text-2xl font-semibold">{t('Sayfa bulunamadı')}</h1>
      <p className="muted-text mt-2 max-w-sm text-sm">
        {t('Aradığınız sayfa taşınmış veya hiç var olmamış olabilir.')}</p>
      <div className="mt-6 flex gap-2">
        <Link to="/panel">
          <Button>{t('Müşteri paneline dön')}</Button>
        </Link>
        <Link to="/admin">
          <Button variant="outline">{t('Yönetim paneli')}</Button>
        </Link>
      </div>
    </div>
  )
}
