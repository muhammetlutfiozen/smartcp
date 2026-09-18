import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  Server, Globe, Receipt, LifeBuoy, ArrowRight, AlertTriangle, Megaphone,
} from 'lucide-react'
import { fetchData } from '@/lib/api'
import { money, date, daysUntil, relative } from '@/lib/format'
import { status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { useAuth } from '@/hooks/useAuth'
import {
  Badge, Button, Card, CardBody, CardHeader, EmptyState, LoadingBlock, Stat,
} from '@/components/ui'
import { t } from '@/i18n'

interface DashboardData {
  summary: {
    active_services: number
    active_domains: number
    unpaid_invoices: number
    unpaid_total: string
    open_tickets: number
    credit: string
    due_soon: number
  }
  unpaid_invoices: { id: number; number: string; total: string; due_date: string; currency: string }[]
  services: { id: number; domain: string; status: string; next_due_date: string; product?: { name: string } }[]
  tickets: { id: number; number: string; subject: string; status: string; last_reply: string }[]
  domains: { id: number; domain: string; status: string; expiry_date: string }[]
  announcements: { id: number; title: string; date: string; slug: string }[]
}

export default function ClientDashboard() {
  const { client } = useAuth()
  const currency = client?.currency ?? 'TRY'

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'dashboard'],
    queryFn: () => fetchData<DashboardData>('/client/dashboard'),
  })

  if (isLoading || !data) {
    return (
      <>
        <PageHeader title={t('Genel Bakış')} />
        <Card>
          <LoadingBlock rows={6} />
        </Card>
      </>
    )
  }

  const { summary } = data
  const hasOverdue = (data.unpaid_invoices ?? []).some((invoice) => (daysUntil(invoice.due_date) ?? 1) < 0)

  return (
    <>
      <PageHeader
        title={`Merhaba, ${client?.first_name ?? ''}`}
        description={t('Hesabınızın güncel durumu.')}
        actions={
          <Link to="/panel/store">
            <Button variant="accent">{t('Yeni sipariş')}</Button>
          </Link>
        }
      />

      {hasOverdue && (
        <div
          role="alert"
          className="mb-6 flex flex-wrap items-center gap-3 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger-bg)] px-4 py-3"
        >
          <AlertTriangle className="size-5 shrink-0 text-[var(--danger)]" />
          <p className="flex-1 text-sm">
            {t('Vadesi geçmiş faturanız var. Hizmetlerinizin kesintiye uğramaması için lütfen ödemenizi tamamlayın.')}</p>
          <Link to="/panel/invoices">
            <Button size="sm" variant="danger">
              {t('Faturaları gör')}</Button>
          </Link>
        </div>
      )}

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Stat
          label={t('Aktif Hizmet')}
          value={summary.active_services}
          icon={<Server className="size-5" />}
          hint={summary.due_soon > 0 ? t('{0} tanesi 30 gün içinde yenilenecek', { 0: summary.due_soon }) : undefined}
        />
        <Stat label={t('Alan Adı')} value={summary.active_domains} icon={<Globe className="size-5" />} tone="info" />
        <Stat
          label={t('Ödenmemiş Fatura')}
          value={summary.unpaid_invoices}
          hint={money(summary.unpaid_total, currency)}
          icon={<Receipt className="size-5" />}
          tone={summary.unpaid_invoices > 0 ? 'warning' : 'success'}
        />
        <Stat
          label={t('Açık Talep')}
          value={summary.open_tickets}
          icon={<LifeBuoy className="size-5" />}
          tone={summary.open_tickets > 0 ? 'warning' : 'neutral'}
        />
      </div>

      <div className="mt-6 grid gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader
            title={t('Hizmetlerim')}
            action={
              <Link to="/panel/services" className="text-sm text-[var(--primary)] hover:underline">
                {t('Tümü')}{' '}<ArrowRight className="inline size-3" />
              </Link>
            }
          />
          {(data.services ?? []).length === 0 ? (
            <EmptyState
              icon={<Server className="size-5" />}
              title={t('Henüz hizmetiniz yok')}
              description={t('Mağazadan bir paket seçerek başlayabilirsiniz.')}
              action={
                <Link to="/panel/store">
                  <Button size="sm">{t('Paketleri incele')}</Button>
                </Link>
              }
            />
          ) : (
            <ul className="divide-y divide-[var(--border)]">
              {(data.services ?? []).map((service) => {
                const info = status('service', service.status)
                return (
                  <li key={service.id}>
                    <Link
                      to={`/panel/services/${service.id}`}
                      className="flex items-center gap-3 px-5 py-3 transition-colors hover:bg-[var(--muted)]/50"
                    >
                      <div className="min-w-0 flex-1">
                        <p className="truncate font-medium">{service.domain || '—'}</p>
                        <p className="muted-text truncate text-sm">{service.product?.name}</p>
                      </div>
                      <div className="hidden text-right sm:block">
                        <p className="data-label">{t('Yenileme')}</p>
                        <p className="tabular text-sm">{date(service.next_due_date)}</p>
                      </div>
                      <Badge tone={info.tone} dot>
                        {info.label}
                      </Badge>
                    </Link>
                  </li>
                )
              })}
            </ul>
          )}
        </Card>

        <div className="space-y-6">
          <Card>
            <CardHeader title={t('Ödenmemiş faturalar')} />
            {(data.unpaid_invoices ?? []).length === 0 ? (
              <CardBody>
                <p className="muted-text text-sm">{t('Bekleyen ödemeniz yok. 🎉')}</p>
              </CardBody>
            ) : (
              <ul className="divide-y divide-[var(--border)]">
                {(data.unpaid_invoices ?? []).map((invoice) => {
                  const remaining = daysUntil(invoice.due_date) ?? 0
                  return (
                    <li key={invoice.id}>
                      <Link
                        to={`/panel/invoices/${invoice.id}`}
                        className="flex items-center justify-between gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                      >
                        <div className="min-w-0">
                          <p className="font-mono text-sm">{invoice.number}</p>
                          <p
                            className={
                              remaining < 0
                                ? 'text-xs text-[var(--danger)]'
                                : 'muted-text text-xs'
                            }
                          >
                            {remaining < 0
                              ? t('{0} gün gecikti', { 0: Math.abs(remaining) })
                              : t('{0} gün kaldı', { 0: remaining })}
                          </p>
                        </div>
                        <span className="tabular text-sm font-semibold">
                          {money(invoice.total, invoice.currency)}
                        </span>
                      </Link>
                    </li>
                  )
                })}
              </ul>
            )}
          </Card>

          <Card>
            <CardHeader title={t('Duyurular')} />
            {(data.announcements ?? []).length === 0 ? (
              <CardBody>
                <p className="muted-text text-sm">{t('Yeni duyuru yok.')}</p>
              </CardBody>
            ) : (
              <ul className="divide-y divide-[var(--border)]">
                {(data.announcements ?? []).map((announcement) => (
                  <li key={announcement.id} className="flex gap-3 px-5 py-3">
                    <Megaphone className="muted-text mt-0.5 size-4 shrink-0" />
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium">{announcement.title}</p>
                      <p className="muted-text text-xs">{relative(announcement.date)}</p>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
      </div>

      {(data.domains ?? []).length > 0 && (
        <Card className="mt-6">
          <CardHeader
            title={t('Alan adlarım')}
            action={
              <Link to="/panel/domains" className="text-sm text-[var(--primary)] hover:underline">
                {t('Tümü')}{' '}<ArrowRight className="inline size-3" />
              </Link>
            }
          />
          <ul className="divide-y divide-[var(--border)]">
            {(data.domains ?? []).map((domain) => {
              const info = status('domain', domain.status)
              const remaining = daysUntil(domain.expiry_date)
              return (
                <li key={domain.id}>
                  <Link
                    to={`/panel/domains/${domain.id}`}
                    className="flex items-center gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                  >
                    <Globe className="muted-text size-4 shrink-0" />
                    <span className="min-w-0 flex-1 truncate font-medium">{domain.domain}</span>
                    <span
                      className={
                        remaining !== null && remaining < 30
                          ? 'tabular text-sm text-[var(--warning)]'
                          : 'muted-text tabular text-sm'
                      }
                    >
                      {date(domain.expiry_date)}
                    </span>
                    <Badge tone={info.tone}>{info.label}</Badge>
                  </Link>
                </li>
              )
            })}
          </ul>
        </Card>
      )}
    </>
  )
}
