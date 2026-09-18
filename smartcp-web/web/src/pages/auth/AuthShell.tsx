import type { ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { fetchData } from '@/lib/api'
import { ThemeToggle } from '@/layouts/Shell'
import { t } from '@/i18n'

interface Bootstrap {
  company_name: string
  support_email: string
  registration_open: boolean
  tos_url: string
}

export function useBootstrap() {
  return useQuery({
    queryKey: ['bootstrap'],
    queryFn: () => fetchData<Bootstrap>('/bootstrap'),
    staleTime: 5 * 60_000,
  })
}

/** AuthShell is the split layout every sign-in screen shares: a compact form
 *  on the left and a brand panel on the right that collapses away on mobile. */
export function AuthShell({
  title,
  description,
  children,
  footer,
  highlight,
}: {
  title: string
  description?: string
  children: ReactNode
  footer?: ReactNode
  highlight?: { heading: string; points: string[] }
}) {
  const { data } = useBootstrap()
  const company = data?.company_name ?? 'Smart CP'

  return (
    <div className="grid min-h-screen lg:grid-cols-[1fr_minmax(0,42rem)]">
      <div className="flex flex-col justify-center px-6 py-12 sm:px-12 lg:px-16">
        <div className="mx-auto w-full max-w-sm">
          <div className="mb-8 flex items-center justify-between">
            <div className="flex items-center gap-2.5">
              <span className="flex size-9 items-center justify-center rounded-xl bg-[var(--primary)] text-sm font-bold text-white">
                S</span>
              <span className="font-semibold">{company}</span>
            </div>
            <ThemeToggle />
          </div>

          <h1 className="text-2xl font-semibold">{title}</h1>
          {description && <p className="muted-text mt-1.5 text-sm">{description}</p>}

          <div className="mt-7">{children}</div>

          {footer && <div className="mt-6 text-sm">{footer}</div>}
        </div>
      </div>

      {/* Decorative brand panel; hidden from assistive technology. */}
      <aside
        className="relative hidden overflow-hidden bg-[var(--primary)] lg:flex lg:flex-col lg:justify-center lg:px-16"
        aria-hidden
      >
        <div
          className="absolute inset-0 opacity-25"
          style={{
            backgroundImage:
              'radial-gradient(circle at 20% 20%, rgba(255,255,255,.35), transparent 45%), radial-gradient(circle at 80% 70%, rgba(234,88,12,.5), transparent 50%)',
          }}
        />
        <div className="relative text-white">
          <p className="font-mono text-xs tracking-[0.2em] uppercase opacity-70">
            {t('Hosting Kontrol Paneli')}</p>
          <h2 className="mt-4 max-w-md text-3xl leading-tight font-semibold">
            {highlight?.heading ?? t('Hosting işinizin tamamı tek panelde.')}
          </h2>
          <ul className="mt-8 space-y-3 text-sm opacity-90">
            {(
              highlight?.points ?? [
                'Otomatik sağlama, faturalama ve tahsilat',
                'cPanel, Plesk, DirectAdmin, Proxmox ve daha fazlası',
                'Alan adı kaydı, transferi ve DNS yönetimi',
                'Entegre destek sistemi ve bilgi bankası',
              ]
            ).map((point) => (
              <li key={point} className="flex items-start gap-2.5">
                <span className="mt-1.5 size-1.5 shrink-0 rounded-full bg-[var(--accent)]" />
                {point}
              </li>
            ))}
          </ul>
        </div>
      </aside>
    </div>
  )
}
