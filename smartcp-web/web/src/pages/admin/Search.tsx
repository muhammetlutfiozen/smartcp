import { Link, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Users, Server, Globe, Receipt, LifeBuoy } from 'lucide-react'
import { fetchData } from '@/lib/api'
import { money, relative } from '@/lib/format'
import { status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { Badge, Card, CardHeader, EmptyState, LoadingBlock } from '@/components/ui'
import { t } from '@/i18n'

interface SearchResults {
  clients: { id: number; first_name: string; last_name: string; company_name: string; email: string; status: string }[]
  services: { id: number; domain: string; status: string; product?: { name: string } }[]
  domains: { id: number; domain: string; status: string }[]
  invoices: { id: number; number: string; total: string; status: string; currency: string }[]
  tickets: { id: number; number: string; subject: string; status: string; last_reply: string }[]
}

export default function AdminSearch() {
  const [params] = useSearchParams()
  const query = params.get('q') ?? ''

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'search', query],
    queryFn: () => fetchData<SearchResults>('/admin/search', { q: query }),
    enabled: query.length > 1,
  })

  const total =
    (data?.clients?.length ?? 0) +
    (data?.services?.length ?? 0) +
    (data?.domains?.length ?? 0) +
    (data?.invoices?.length ?? 0) +
    (data?.tickets?.length ?? 0)

  return (
    <>
      <PageHeader title={t('Arama sonuçları')} description={t('"{0}" için {1} sonuç', { 0: query, 1: total })} />

      {isLoading ? (
        <Card>
          <LoadingBlock rows={6} />
        </Card>
      ) : total === 0 ? (
        <Card>
          <EmptyState
            title={t('Sonuç bulunamadı')}
            description={t('Farklı bir anahtar kelime deneyin: e-posta, alan adı, fatura numarası veya talep numarası.')}
          />
        </Card>
      ) : (
        <div className="space-y-6">
          {data!.clients.length > 0 && (
            <Card>
              <CardHeader title={t('Müşteriler')} />
              <ul className="divide-y divide-[var(--border)]">
                {data!.clients.map((client) => (
                  <li key={client.id}>
                    <Link
                      to={`/admin/clients/${client.id}`}
                      className="flex items-center gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                    >
                      <Users className="muted-text size-4" />
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-sm font-medium">
                          {client.company_name || `${client.first_name} ${client.last_name}`}
                        </p>
                        <p className="muted-text truncate text-xs">{client.email}</p>
                      </div>
                      <Badge tone={status('client', client.status).tone}>
                        {status('client', client.status).label}
                      </Badge>
                    </Link>
                  </li>
                ))}
              </ul>
            </Card>
          )}

          {data!.services.length > 0 && (
            <Card>
              <CardHeader title={t('Hizmetler')} />
              <ul className="divide-y divide-[var(--border)]">
                {data!.services.map((service) => (
                  <li key={service.id}>
                    <Link
                      to={`/admin/services/${service.id}`}
                      className="flex items-center gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                    >
                      <Server className="muted-text size-4" />
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-sm font-medium">{service.domain}</p>
                        <p className="muted-text truncate text-xs">{service.product?.name}</p>
                      </div>
                      <Badge tone={status('service', service.status).tone}>
                        {status('service', service.status).label}
                      </Badge>
                    </Link>
                  </li>
                ))}
              </ul>
            </Card>
          )}

          {data!.domains.length > 0 && (
            <Card>
              <CardHeader title={t('Alan adları')} />
              <ul className="divide-y divide-[var(--border)]">
                {data!.domains.map((domain) => (
                  <li key={domain.id} className="flex items-center gap-3 px-5 py-3">
                    <Globe className="muted-text size-4" />
                    <span className="flex-1 truncate text-sm font-medium">{domain.domain}</span>
                    <Badge tone={status('domain', domain.status).tone}>
                      {status('domain', domain.status).label}
                    </Badge>
                  </li>
                ))}
              </ul>
            </Card>
          )}

          {data!.invoices.length > 0 && (
            <Card>
              <CardHeader title={t('Faturalar')} />
              <ul className="divide-y divide-[var(--border)]">
                {data!.invoices.map((invoice) => (
                  <li key={invoice.id}>
                    <Link
                      to={`/admin/invoices/${invoice.id}`}
                      className="flex items-center gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                    >
                      <Receipt className="muted-text size-4" />
                      <span className="flex-1 font-mono text-sm">{invoice.number}</span>
                      <span className="tabular text-sm">{money(invoice.total, invoice.currency)}</span>
                      <Badge tone={status('invoice', invoice.status).tone}>
                        {status('invoice', invoice.status).label}
                      </Badge>
                    </Link>
                  </li>
                ))}
              </ul>
            </Card>
          )}

          {data!.tickets.length > 0 && (
            <Card>
              <CardHeader title={t('Destek talepleri')} />
              <ul className="divide-y divide-[var(--border)]">
                {data!.tickets.map((ticket) => (
                  <li key={ticket.id}>
                    <Link
                      to={`/admin/tickets/${ticket.id}`}
                      className="flex items-center gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                    >
                      <LifeBuoy className="muted-text size-4" />
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-sm font-medium">{ticket.subject}</p>
                        <p className="muted-text text-xs">
                          {ticket.number} · {relative(ticket.last_reply)}
                        </p>
                      </div>
                      <Badge tone={status('ticket', ticket.status).tone}>
                        {status('ticket', ticket.status).label}
                      </Badge>
                    </Link>
                  </li>
                ))}
              </ul>
            </Card>
          )}
        </div>
      )}
    </>
  )
}
