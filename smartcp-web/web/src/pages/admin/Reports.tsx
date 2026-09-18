import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  Bar, BarChart, CartesianGrid, Cell, Legend, Line, LineChart, Pie, PieChart,
  ResponsiveContainer, Tooltip, XAxis, YAxis,
} from 'recharts'
import { fetchData } from '@/lib/api'
import { money, number, percent } from '@/lib/format'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { useTheme } from '@/hooks/useTheme'
import { Card, CardBody, Field, Input, LoadingBlock, Tabs } from '@/components/ui'
import { t } from '@/i18n'

/* A five-colour categorical ramp keeps every series distinguishable in both
   themes without relying on hue alone for meaning. */
const SERIES = ['#2563EB', '#EA580C', '#22C55E', '#8B5CF6', '#06B6D4', '#F59E0B']

export default function AdminReports() {
  const [tab, setTab] = useTabParam('revenue')
  const today = new Date().toISOString().slice(0, 10)
  const monthAgo = new Date(Date.now() - 30 * 86_400_000).toISOString().slice(0, 10)
  const [from, setFrom] = useState(monthAgo)
  const [to, setTo] = useState(today)

  return (
    <>
      <PageHeader title={t('Raporlar')} description={t('Finansal ve operasyonel analiz.')} />

      <Card>
        <Tabs
          tabs={[
            { id: 'revenue', label: t('Gelir') },
            { id: 'products', label: t('Ürün bazlı') },
            { id: 'payment-methods', label: t('Ödeme yöntemleri') },
            { id: 'growth', label: t('Büyüme') },
            { id: 'churn', label: t('Kayıp oranı') },
          ]}
          active={tab}
          onChange={setTab}
        />

        <div className="flex flex-wrap gap-4 border-b border-[var(--border)] p-4">
          <Field label={t('Başlangıç')} htmlFor="from" className="w-44">
            <Input id="from" type="date" value={from} onChange={(event) => setFrom(event.target.value)} />
          </Field>
          <Field label={t('Bitiş')} htmlFor="to" className="w-44">
            <Input id="to" type="date" value={to} onChange={(event) => setTo(event.target.value)} />
          </Field>
        </div>

        {tab === 'revenue' && <RevenueReport from={from} to={to} />}
        {tab === 'products' && <ProductReport />}
        {tab === 'payment-methods' && <GatewayReport from={from} to={to} />}
        {tab === 'growth' && <GrowthReport />}
        {tab === 'churn' && <ChurnReport from={from} to={to} />}
      </Card>
    </>
  )
}

function useAxisColors() {
  const { resolved } = useTheme()
  return {
    axis: resolved === 'dark' ? '#94A3B8' : '#475569',
    grid: resolved === 'dark' ? '#1A1E2F' : '#E2E8F0',
    tooltip: {
      background: 'var(--card)',
      border: '1px solid var(--border)',
      borderRadius: 10,
      fontSize: 13,
      color: 'var(--fg)',
    },
  }
}

function RevenueReport({ from, to }: { from: string; to: string }) {
  const colors = useAxisColors()
  const { data, isLoading } = useQuery({
    queryKey: ['report', 'revenue', from, to],
    queryFn: () =>
      fetchData<{ date: string; amount: string; count: number }[]>('/admin/reports', {
        report: 'revenue_series',
        from,
        to,
      }),
  })

  if (isLoading) return <LoadingBlock rows={6} />

  const chart = (data ?? []).map((point) => ({
    date: point.date.slice(5),
    amount: Number(point.amount),
    count: point.count,
  }))
  const total = chart.reduce((sum, point) => sum + point.amount, 0)

  return (
    <CardBody>
      <p className="muted-text mb-4 text-sm">
        {t('Seçili dönemde toplam')}{' '}<strong className="text-[var(--fg)]">{money(total)}</strong> {t('tahsil edildi.')}</p>
      <div className="h-80">
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={chart} margin={{ top: 5, right: 8, left: 0, bottom: 0 }}>
            <CartesianGrid strokeDasharray="3 3" stroke={colors.grid} vertical={false} />
            <XAxis dataKey="date" tick={{ fontSize: 11, fill: colors.axis }} tickLine={false} axisLine={false} minTickGap={24} />
            <YAxis tick={{ fontSize: 11, fill: colors.axis }} tickLine={false} axisLine={false} width={70} />
            <Tooltip
              contentStyle={colors.tooltip}
              formatter={(value: number, name) =>
                name === 'amount' ? [money(value), 'Tahsilat'] : [value, 'İşlem']
              }
            />
            <Line type="monotone" dataKey="amount" stroke={SERIES[0]} strokeWidth={2} dot={false} />
          </LineChart>
        </ResponsiveContainer>
      </div>
    </CardBody>
  )
}

function ProductReport() {
  const colors = useAxisColors()
  const { data, isLoading } = useQuery({
    queryKey: ['report', 'products'],
    queryFn: () =>
      fetchData<{ product_id: number; product_name: string; services: number; mrr: string }[]>(
        '/admin/reports',
        { report: 'income_by_product' },
      ),
  })

  if (isLoading) return <LoadingBlock rows={6} />

  const chart = (data ?? [])
    .map((row) => ({ name: row.product_name || t('Silinmiş ürün'), mrr: Number(row.mrr), services: row.services }))
    .sort((a, b) => b.mrr - a.mrr)
    .slice(0, 10)

  return (
    <CardBody>
      <div className="h-80">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={chart} layout="vertical" margin={{ left: 12, right: 16 }}>
            <CartesianGrid strokeDasharray="3 3" stroke={colors.grid} horizontal={false} />
            <XAxis type="number" tick={{ fontSize: 11, fill: colors.axis }} tickLine={false} axisLine={false} />
            <YAxis
              type="category"
              dataKey="name"
              tick={{ fontSize: 11, fill: colors.axis }}
              tickLine={false}
              axisLine={false}
              width={140}
            />
            <Tooltip contentStyle={colors.tooltip} formatter={(value: number) => [money(value), 'MRR']} />
            <Bar dataKey="mrr" fill={SERIES[0]} radius={[0, 6, 6, 0]} />
          </BarChart>
        </ResponsiveContainer>
      </div>

      <div className="mt-6 overflow-x-auto">
        <table className="w-full min-w-max text-sm">
          <thead>
            <tr className="border-b border-[var(--border)]">
              <th className="data-label px-3 py-2 text-left">{t('Ürün')}</th>
              <th className="data-label px-3 py-2 text-right">{t('Hizmet')}</th>
              <th className="data-label px-3 py-2 text-right">{t('Aylık gelir')}</th>
            </tr>
          </thead>
          <tbody>
            {data?.map((row) => (
              <tr key={row.product_id} className="border-b border-[var(--border)] last:border-0">
                <td className="px-3 py-2">{row.product_name || t('Silinmiş ürün')}</td>
                <td className="tabular px-3 py-2 text-right">{number(row.services)}</td>
                <td className="tabular px-3 py-2 text-right font-medium">{money(row.mrr)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </CardBody>
  )
}

function GatewayReport({ from, to }: { from: string; to: string }) {
  const colors = useAxisColors()
  const { data, isLoading } = useQuery({
    queryKey: ['report', 'gateways', from, to],
    queryFn: () =>
      fetchData<{ gateway: string; count: number; total: string; fees: string }[]>('/admin/reports', {
        report: 'income_by_gateway',
        from,
        to,
      }),
  })

  if (isLoading) return <LoadingBlock rows={6} />

  const chart = (data ?? []).map((row) => ({
    name: row.gateway || 'Bilinmiyor',
    value: Number(row.total),
  }))

  return (
    <CardBody className="grid gap-6 lg:grid-cols-2">
      <div className="h-72">
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Pie data={chart} dataKey="value" nameKey="name" innerRadius={60} outerRadius={100} paddingAngle={2}>
              {chart.map((_, index) => (
                <Cell key={index} fill={SERIES[index % SERIES.length]} />
              ))}
            </Pie>
            <Tooltip contentStyle={colors.tooltip} formatter={(value: number) => money(value)} />
            <Legend wrapperStyle={{ fontSize: 12 }} />
          </PieChart>
        </ResponsiveContainer>
      </div>

      <div className="overflow-x-auto">
        <table className="w-full min-w-max text-sm">
          <thead>
            <tr className="border-b border-[var(--border)]">
              <th className="data-label px-3 py-2 text-left">{t('Yöntem')}</th>
              <th className="data-label px-3 py-2 text-right">{t('İşlem')}</th>
              <th className="data-label px-3 py-2 text-right">{t('Tutar')}</th>
              <th className="data-label px-3 py-2 text-right">{t('Komisyon')}</th>
            </tr>
          </thead>
          <tbody>
            {data?.map((row) => (
              <tr key={row.gateway} className="border-b border-[var(--border)] last:border-0">
                <td className="px-3 py-2">{row.gateway || '—'}</td>
                <td className="tabular px-3 py-2 text-right">{number(row.count)}</td>
                <td className="tabular px-3 py-2 text-right font-medium">{money(row.total)}</td>
                <td className="tabular muted-text px-3 py-2 text-right">{money(row.fees)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </CardBody>
  )
}

function GrowthReport() {
  const colors = useAxisColors()
  const { data, isLoading } = useQuery({
    queryKey: ['report', 'growth'],
    queryFn: () =>
      fetchData<{ month: string; count: number }[]>('/admin/reports', { report: 'client_growth' }),
  })

  if (isLoading) return <LoadingBlock rows={6} />

  return (
    <CardBody>
      <div className="h-80">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={data ?? []}>
            <CartesianGrid strokeDasharray="3 3" stroke={colors.grid} vertical={false} />
            <XAxis dataKey="month" tick={{ fontSize: 11, fill: colors.axis }} tickLine={false} axisLine={false} />
            <YAxis tick={{ fontSize: 11, fill: colors.axis }} tickLine={false} axisLine={false} allowDecimals={false} />
            <Tooltip contentStyle={colors.tooltip} formatter={(value: number) => [value, 'Yeni müşteri']} />
            <Bar dataKey="count" fill={SERIES[2]} radius={[6, 6, 0, 0]} />
          </BarChart>
        </ResponsiveContainer>
      </div>
    </CardBody>
  )
}

function ChurnReport({ from, to }: { from: string; to: string }) {
  const { data, isLoading } = useQuery({
    queryKey: ['report', 'churn', from, to],
    queryFn: () =>
      fetchData<{
        new: number
        cancelled: number
        terminated: number
        churn_rate: number
        active_at_start: number
      }>('/admin/reports', { report: 'churn', from, to }),
  })

  if (isLoading || !data) return <LoadingBlock rows={4} />

  return (
    <CardBody className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <Tile label={t('Dönem başı hizmet')} value={number(data.active_at_start)} />
      <Tile label={t('Yeni hizmet')} value={number(data.new)} tone="success" />
      <Tile label={t('İptal + sonlandırma')} value={number(data.cancelled + data.terminated)} tone="danger" />
      <Tile label={t('Kayıp oranı')} value={percent(data.churn_rate)} tone={data.churn_rate > 5 ? 'danger' : 'success'} />
    </CardBody>
  )
}

function Tile({
  label, value, tone,
}: {
  label: string
  value: string
  tone?: 'success' | 'danger'
}) {
  return (
    <div className="rounded-lg border border-[var(--border)] p-4">
      <p className="data-label">{label}</p>
      <p
        className={
          tone === 'success'
            ? 'tabular mt-1 text-2xl font-semibold text-[var(--success)]'
            : tone === 'danger'
              ? 'tabular mt-1 text-2xl font-semibold text-[var(--danger)]'
              : 'tabular mt-1 text-2xl font-semibold'
        }
      >
        {value}
      </p>
    </div>
  )
}
