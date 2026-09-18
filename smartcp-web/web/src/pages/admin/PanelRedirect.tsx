import { useEffect, useState } from 'react'
import { useParams } from 'react-router-dom'
import { AlertTriangle, ExternalLink, Loader2 } from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { Button } from '@/components/ui'
import { t } from '@/i18n'

interface PanelLink {
  url: string
  single_sign_on: boolean
  server?: string
}

/** PanelRedirect is the page a "Panele gir" link opens in its new tab. The
 *  link itself is an ordinary anchor, so no browser treats it as a pop-up;
 *  this page then asks the API for the session and sends the tab on its way.
 *  A failure stays visible here instead of leaving a blank tab. */
export default function PanelRedirect() {
  const { kind, id } = useParams()
  const [state, setState] = useState<{ error?: string; link?: PanelLink }>({})

  useEffect(() => {
    let cancelled = false
    // Three callers share this page: staff opening a server, staff opening a
    // customer's account, and a customer opening their own.
    const path =
      kind === 'hizmet'
        ? `/admin/services/${id}/login`
        : kind === 'musteri-hizmet'
          ? `/client/services/${id}/login`
          : `/admin/servers/${id}/login`
    api
      .post<PanelLink>(path)
      .then((result) => {
        if (cancelled) return
        setState({ link: result.data })
        // replace() keeps this page out of the tab's history, so "back" does
        // not land on a redirect that fires again.
        window.location.replace(result.data.url)
      })
      .catch((error: unknown) => {
        if (cancelled) return
        setState({ error: error instanceof ApiError ? error.message : t('Panele giriş alınamadı.') })
      })
    return () => {
      cancelled = true
    }
  }, [kind, id])

  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--bg)] p-6">
      <div className="w-full max-w-md rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-8 text-center">
        {state.error ? (
          <>
            <div className="mx-auto mb-4 flex size-12 items-center justify-center rounded-full bg-[var(--danger-bg)] text-[var(--danger)]">
              <AlertTriangle className="size-6" />
            </div>
            <h1 className="text-lg font-semibold">{t('Panele giriş yapılamadı')}</h1>
            <p className="muted-text mt-2 text-sm">{state.error}</p>
            <Button className="mt-6" variant="outline" onClick={() => window.close()}>
              {t('Bu sekmeyi kapat')}</Button>
          </>
        ) : state.link ? (
          <>
            <ExternalLink className="mx-auto mb-4 size-8 text-[var(--primary)]" />
            <h1 className="text-lg font-semibold">{t('Yönlendiriliyorsunuz…')}</h1>
            <p className="muted-text mt-2 text-sm">
              {state.link.single_sign_on !== false
                ? t('Oturum açıldı, panel yükleniyor.')
                : t('Bu modül tek tıkla giriş desteklemiyor; panelin giriş sayfası açılıyor.')}
            </p>
            <a
              href={state.link.url}
              className="mt-4 inline-block text-sm text-[var(--primary)] underline"
            >
              {t('Otomatik açılmazsa buraya tıklayın')}</a>
          </>
        ) : (
          <>
            <Loader2 className="mx-auto mb-4 size-8 animate-spin text-[var(--primary)]" />
            <h1 className="text-lg font-semibold">{t('Panele bağlanılıyor…')}</h1>
            <p className="muted-text mt-2 text-sm">
              {t('Oturum bağlantısı alınıyor, birkaç saniye sürebilir.')}</p>
          </>
        )}
      </div>
    </div>
  )
}
