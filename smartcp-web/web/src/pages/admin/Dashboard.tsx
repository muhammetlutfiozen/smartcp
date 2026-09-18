import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis,
} from 'recharts'
import {
  Users, Server, Receipt, LifeBuoy, TrendingUp, AlertTriangle, ShoppingCart,
  Globe, ArrowRight, HardDrive,
} from 'lucide-react'
import { fetchData } from '@/lib/api'
import { money, date, number, relative } from '@/lib/format'
import { status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { useTheme } from '@/hooks/useTheme'
import {
  Badge, Card, CardBody, CardHeader, LoadingBlock, Stat,
} from '@/components/ui'
import {
  AutomationWidget, ClientActivityWidget, HealthWidget, StaffOnlineWidget, SupportWidget, TodoWidget,
  type AutomationSummary, type ClientLogin, type HealthCheck, type StaffPresence, type SupportSummary, type Todo,
} from './DashboardWidgets'
import { t } from '@/i18n'

interface Dashboard {
  income: {
    today: string
    yesterday: string
    this_month: string
    last_month: string
    this_year: string
    outstanding: string
    overdue: string
    mrr: string
  }
  counts: {
    clients: number
    active_clients: number
    services: number
    active_services: number
    suspended_services: number
    domains: number
    pending_orders: number
    open_tickets: number
    unpaid_invoices: number
    overdue_invoices: number
    servers_down: number
  }
  revenue_series: { date: string; amount: string; count: number }[]
  recent_orders: { id: number; number: string; amount: string; status: string; date: string; currency: string; client?: { first_name: string; last_name: string; company_name: string } }[]
  recent_tickets: { id: number; number: string; subject: string; status: string; last_reply: string; department?: { name: string } }[]
  overdue_invoices: { id: number; number: string; total: string; due_date: string; currency: string; client?: { first_name: string; last_name: string } }[]
  expiring_domains: { id: number; domain: string; expiry_date: string }[]
  server_health: { id: number; name: string; reachable: boolean; active_accounts: number; status_message: string }[]
  currency: string
  support: SupportSummary
  automation: AutomationSummary
  staff_online: StaffPresence[] | null
  client_logins: ClientLogin[] | null
  todos: Todo[] | null
  health_checks: HealthCheck[] | null
}

export default function AdminDashboard() {
  const { resolved } = useTheme()

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'dashboard'],
    queryFn: () => fetchData<Dashboard>('/admin/dashboard'),
  })

  if (isLoading || !data) {
    return (
      <>
        <PageHeader title={t('Kontrol Paneli')} />
        <Card>
          <LoadingBlock rows={8} />
        </Card>
      </>
    )
  }

  const { income, counts, currency } = data
  const chartData = (data.revenue_series ?? []).map((point) => ({
    date: point.date,
    amount: Number(point.amount),
    label: date(point.date),
  }))
  const monthDelta =
    Number(income.last_month) > 0
      ? ((Number(income.this_month) - Number(income.last_month)) / Number(income.last_month)) * 100
      : null

  const axisColor = resolved === 'dark' ? '#94A3B8' : '#475569'
  const gridColor = resolved === 'dark' ? '#1A1E2F' : '#E2E8F0'

  return (
    <>
      <PageHeader title={t('Kontrol Paneli')} description={t('İşletmenizin anlık görünümü.')} />

      {(counts.servers_down > 0 || counts.overdue_invoices > 0) && (
        <div className="mb-6 grid gap-3 sm:grid-cols-2">
          {counts.servers_down > 0 && (
            <Link
              to="/admin/servers"
              className="flex items-center gap-3 rounded-xl border border-[var(--danger)]/30 bg-[var(--danger-bg)] px-4 py-3 transition-opacity hover:opacity-90"
            >
              <AlertTriangle className="size-5 shrink-0 text-[var(--danger)]" />
              <p className="text-sm">
                <strong>{counts.servers_down}</strong> {t('sunucuya erişilemiyor.')}</p>
              <ArrowRight className="ml-auto size-4" />
            </Link>
          )}
          {counts.overdue_invoices > 0 && (
            <Link
              to="/admin/invoices?status=overdue"
              className="flex items-center gap-3 rounded-xl border border-[var(--warning)]/30 bg-[var(--warning-bg)] px-4 py-3 transition-opacity hover:opacity-90"
            >
              <Receipt className="size-5 shrink-0 text-[var(--warning)]" />
              <p className="text-sm">
                <strong>{counts.overdue_invoices}</strong> {t('vadesi geçmiş fatura ·')}{' '}
                {money(income.overdue, currency)}
              </p>
              <ArrowRight className="ml-auto size-4" />
            </Link>
          )}
        </div>
      )}

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Stat
          label={t('Bu ay gelir')}
          value={money(income.this_month, currency)}
          hint={
            monthDelta === null
              ? t('Geçen ay {0}', { 0: money(income.last_month, currency) })
              : t('Geçen aya göre %{0}', { 0: monthDelta.toFixed(1) })
          }
          icon={<TrendingUp className="size-5" />}
          tone={monthDelta !== null && monthDelta < 0 ? 'warning' : 'success'}
        />
        <Stat
          label={t('Aylık yinelenen gelir')}
          value={money(income.mrr, currency)}
          hint={t('{0} aktif hizmet', { 0: number(counts.active_services) })}
          icon={<Receipt className="size-5" />}
        />
        <Stat
          label={t('Tahsil edilmemiş')}
          value={money(income.outstanding, currency)}
          hint={t('{0} ödenmemiş fatura', { 0: counts.unpaid_invoices })}
          icon={<Receipt className="size-5" />}
          tone={counts.overdue_invoices > 0 ? 'warning' : 'neutral'}
        />
        <Stat
          label={t('Bugünkü tahsilat')}
          value={money(income.today, currency)}
          hint={t('Dün {0}', { 0: money(income.yesterday, currency) })}
          icon={<TrendingUp className="size-5" />}
          tone="info"
        />
      </div>

      <div className="mt-4 grid gap-4 sm:grid-cols-2 xl:grid-cols-5">
        <Stat label={t('Müşteri')} value={number(counts.active_clients)} icon={<Users className="size-5" />} />
        <Stat label={t('Aktif hizmet')} value={number(counts.active_services)} icon={<Server className="size-5" />} tone="success" />
        <Stat
          label={t('Askıdaki hizmet')}
          value={number(counts.suspended_services)}
          icon={<Server className="size-5" />}
          tone={counts.suspended_services > 0 ? 'warning' : 'neutral'}
        />
        <Stat label={t('Alan adı')} value={number(counts.domains)} icon={<Globe className="size-5" />} tone="info" />
        <Stat
          label={t('Bekleyen sipariş')}
          value={number(counts.pending_orders)}
          icon={<ShoppingCart className="size-5" />}
          tone={counts.pending_orders > 0 ? 'warning' : 'neutral'}
        />
      </div>

      <div className="mt-6 grid gap-6 md:grid-cols-2 xl:grid-cols-3">
        <SupportWidget support={data.support} />
        <AutomationWidget automation={{ ...data.automation, recent_runs: data.automation.recent_runs ?? [] }} />
        <HealthWidget checks={data.health_checks ?? []} />
        <TodoWidget todos={data.todos ?? []} />
        <StaffOnlineWidget staff={data.staff_online ?? []} />
        <ClientActivityWidget logins={data.client_logins ?? []} />
      </div>

      <Card className="mt-6">
        <CardHeader title={t('Son 30 günün tahsilatı')} description={`Toplam ${money(income.this_month, currency)}`} />
        <CardBody>
          <div className="h-64 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={chartData} margin={{ top: 5, right: 8, left: 0, bottom: 0 }}>
                <defs>
                  <linearGradient id="revenue" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="#2563EB" stopOpacity={0.35} />
                    <stop offset="100%" stopColor="#2563EB" stopOpacity={0.02} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="3 3" stroke={gridColor} vertical={false} />
                <XAxis
                  dataKey="label"
                  tick={{ fontSize: 11, fill: axisColor }}
                  tickLine={false}
                  axisLine={false}
                  interval="preserveStartEnd"
                  minTickGap={28}
                />
                <YAxis
                  tick={{ fontSize: 11, fill: axisColor }}
                  tickLine={false}
                  axisLine={false}
                  width={62}
                  tickFormatter={(value: number) => money(value, currency).replace(/[,.]00$/, '')}
                />
                <Tooltip
                  formatter={(value: number) => [money(value, currency), 'Tahsilat']}
                  contentStyle={{
                    background: 'var(--card)',
                    border: '1px solid var(--border)',
                    borderRadius: 10,
                    fontSize: 13,
                    color: 'var(--fg)',
                  }}
                />
                <Area
                  type="monotone"
                  dataKey="amount"
                  stroke="#2563EB"
                  strokeWidth={2}
                  fill="url(#revenue)"
                />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </CardBody>
      </Card>

      <div className="mt-6 grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader
            title={t('Son siparişler')}
            action={
              <Link to="/admin/orders" className="text-sm text-[var(--primary)] hover:underline">
                {t('Tümü')}{' '}<ArrowRight className="inline size-3" />
              </Link>
            }
          />
          <ul className="divide-y divide-[var(--border)]">
            {(data.recent_orders ?? []).map((order) => {
              const info = status('order', order.status)
              const name =
                order.client?.company_name ||
                `${order.client?.first_name ?? ''} ${order.client?.last_name ?? ''}`.trim()
              return (
                <li key={order.id}>
                  <Link
                    to="/admin/orders"
                    className="flex items-center gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-medium">{name || t('Müşteri')}</p>
                      <p className="muted-text font-mono text-xs">{order.number}</p>
                    </div>
                    <span className="tabular text-sm">{money(order.amount, order.currency)}</span>
                    <Badge tone={info.tone}>{info.label}</Badge>
                  </Link>
                </li>
              )
            })}
            {(data.recent_orders ?? []).length === 0 && (
              <li className="muted-text px-5 py-6 text-center text-sm">{t('Henüz sipariş yok.')}</li>
            )}
          </ul>
        </Card>

        <Card>
          <CardHeader
            title={t('Bekleyen destek talepleri')}
            action={
              <Link to="/admin/tickets" className="text-sm text-[var(--primary)] hover:underline">
                {t('Tümü')}{' '}<ArrowRight className="inline size-3" />
              </Link>
            }
          />
          <ul className="divide-y divide-[var(--border)]">
            {(data.recent_tickets ?? []).map((ticket) => {
              const info = status('ticket', ticket.status)
              return (
                <li key={ticket.id}>
                  <Link
                    to={`/admin/tickets/${ticket.id}`}
                    className="flex items-center gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-medium">{ticket.subject}</p>
                      <p className="muted-text text-xs">
                        {ticket.department?.name} · {relative(ticket.last_reply)}
                      </p>
                    </div>
                    <Badge tone={info.tone} dot>
                      {info.label}
                    </Badge>
                  </Link>
                </li>
              )
            })}
            {(data.recent_tickets ?? []).length === 0 && (
              <li className="muted-text px-5 py-6 text-center text-sm">{t('Açık talep yok. 🎉')}</li>
            )}
          </ul>
        </Card>

        <Card>
          <CardHeader title={t('Vadesi geçmiş faturalar')} />
          <ul className="divide-y divide-[var(--border)]">
            {(data.overdue_invoices ?? []).map((invoice) => (
              <li key={invoice.id}>
                <Link
                  to={`/admin/invoices/${invoice.id}`}
                  className="flex items-center gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                >
                  <div className="min-w-0 flex-1">
                    <p className="font-mono text-sm">{invoice.number}</p>
                    <p className="muted-text text-xs">
                      {invoice.client?.first_name} {invoice.client?.last_name} {t('· vade')}{' '}
                      {date(invoice.due_date)}
                    </p>
                  </div>
                  <span className="tabular text-sm font-medium text-[var(--danger)]">
                    {money(invoice.total, invoice.currency)}
                  </span>
                </Link>
              </li>
            ))}
            {(data.overdue_invoices ?? []).length === 0 && (
              <li className="muted-text px-5 py-6 text-center text-sm">{t('Gecikmiş fatura yok.')}</li>
            )}
          </ul>
        </Card>

        <Card>
          <CardHeader
            title={t('Sunucu durumu')}
            action={
              <Link to="/admin/servers" className="text-sm text-[var(--primary)] hover:underline">
                {t('Tümü')}{' '}<ArrowRight className="inline size-3" />
              </Link>
            }
          />
          <ul className="divide-y divide-[var(--border)]">
            {(data.server_health ?? []).map((server) => (
              <li key={server.id} className="flex items-center gap-3 px-5 py-3">
                <HardDrive className="muted-text size-4 shrink-0" />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">{server.name}</p>
                  <p className="muted-text truncate text-xs">
                    {server.reachable ? `${server.active_accounts} hesap` : server.status_message}
                  </p>
                </div>
                <Badge tone={server.reachable ? 'success' : 'danger'} dot>
                  {server.reachable ? t('Çevrimiçi') : t('Erişilemiyor')}
                </Badge>
              </li>
            ))}
            {(data.server_health ?? []).length === 0 && (
              <li className="muted-text px-5 py-6 text-center text-sm">
                {t('Henüz sunucu tanımlanmamış.')}</li>
            )}
          </ul>
        </Card>
      </div>

      {(data.expiring_domains ?? []).length > 0 && (
        <Card className="mt-6">
          <CardHeader title={t('Yakında süresi dolacak alan adları')} />
          <ul className="divide-y divide-[var(--border)]">
            {(data.expiring_domains ?? []).map((domain) => (
              <li key={domain.id} className="flex items-center gap-3 px-5 py-3">
                <Globe className="muted-text size-4 shrink-0" />
                <span className="flex-1 truncate text-sm font-medium">{domain.domain}</span>
                <span className="tabular text-sm text-[var(--warning)]">
                  {date(domain.expiry_date)}
                </span>
              </li>
            ))}
          </ul>
        </Card>
      )}

      <p className="muted-text mt-8 flex items-center gap-2 text-xs">
        <LifeBuoy className="size-3.5" />
        {counts.open_tickets} {t('açık destek talebi ·')}{' '}{number(counts.clients)} {t('toplam müşteri')}</p>
    </>
  )
}
