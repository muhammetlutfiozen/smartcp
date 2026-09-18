import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis, Line, LineChart } from 'recharts'
import { Download, Star } from 'lucide-react'
import { fetchData, tokens } from '@/lib/api'
import { date, dateTime, money } from '@/lib/format'
import { t } from '@/i18n'
import { PageHeader } from '@/layouts/Shell'
import { Button, Card, CardBody, CardHeader, Field, Input, LoadingBlock, Select } from '@/components/ui'

const grid = 'var(--border)'

/** ReportTable is the tabular half every report has under its chart. */
function ReportTable({ headers, rows }: { headers: string[]; rows: (string | number)[][] }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-sm">
        <thead>
          <tr className="border-b border-[var(--border)] text-left">
            {headers.map((header, i) => <th key={header} className={`data-label px-4 py-2 ${i > 0 ? 'text-right' : ''}`}>{header}</th>)}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i} className="border-b border-[var(--border)] last:border-0">
              {row.map((cell, j) => <td key={j} className={`px-4 py-2 ${j > 0 ? 'tabular text-right' : 'font-mono'}`}>{cell}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/* ------------------------------------------------- Daily performance */

interface DayPoint { date: string; orders: number; revenue: string; tickets: number; signups: number; invoices: number }

export function DailyPerformance() {
  const [days, setDays] = useState(30)
  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'report', 'daily', days],
    queryFn: () => fetchData<DayPoint[]>('/admin/reports/daily-performance', { days }),
  })
  const chart = (data ?? []).map((point) => ({ ...point, revenue: Number(point.revenue) }))
  return (
    <>
      <PageHeader title={t('Günlük Performans')} description={t('Gün gün sipariş, tahsilat, talep ve kayıt sayıları.')}
        actions={<Select value={days} onChange={(event) => setDays(Number(event.target.value))} className="w-36"><option value={7}>{t('Son 7 gün')}</option><option value={30}>{t('Son 30 gün')}</option><option value={90}>{t('Son 90 gün')}</option></Select>} />
      {isLoading ? <LoadingBlock rows={6} /> : (
        <div className="space-y-6">
          <Card><CardBody>
            <div className="h-64">
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={chart} margin={{ top: 5, right: 8, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke={grid} vertical={false} />
                  <XAxis dataKey="date" tick={{ fontSize: 11 }} tickFormatter={(value: string) => value.slice(5)} />
                  <YAxis tick={{ fontSize: 11 }} width={40} />
                  <Tooltip />
                  <Bar dataKey="orders" name={t('Sipariş')} fill="#2563EB" radius={[3, 3, 0, 0]} />
                  <Bar dataKey="tickets" name={t('Talep')} fill="#EA580C" radius={[3, 3, 0, 0]} />
                  <Bar dataKey="signups" name={t('Kayıt')} fill="#16A34A" radius={[3, 3, 0, 0]} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          </CardBody></Card>
          <Card><ReportTable headers={[t('Tarih'), t('Sipariş'), t('Tahsilat'), t('Fatura'), t('Talep'), t('Kayıt')]}
            rows={[...(data ?? [])].reverse().map((p) => [date(p.date), p.orders, money(p.revenue), p.invoices, p.tickets, p.signups])} /></Card>
        </div>
      )}
    </>
  )
}

/* --------------------------------------------------- Income forecast */

interface ForecastMonth { month: string; services: string; domains: string; total: string; count: number }

export function IncomeForecast() {
  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'report', 'forecast'],
    queryFn: () => fetchData<ForecastMonth[]>('/admin/reports/income-forecast', { months: 12 }),
  })
  const chart = (data ?? []).map((m) => ({ ...m, services: Number(m.services), domains: Number(m.domains) }))
  return (
    <>
      <PageHeader title={t('Gelir Tahmini')} description={t('Aktif hizmet ve alan adlarının yenileme döngüsüne göre önümüzdeki 12 ayda beklenen gelir. İptaller ve başarısız yenilemeler hesaba katılmaz; bu bir tavan değeridir.')} />
      {isLoading ? <LoadingBlock rows={6} /> : (
        <div className="space-y-6">
          <Card><CardBody>
            <div className="h-64">
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={chart} margin={{ top: 5, right: 8, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke={grid} vertical={false} />
                  <XAxis dataKey="month" tick={{ fontSize: 11 }} />
                  <YAxis tick={{ fontSize: 11 }} width={60} />
                  <Tooltip formatter={(value: number) => money(value)} />
                  <Bar dataKey="services" name={t('Hizmetler')} stackId="a" fill="#2563EB" />
                  <Bar dataKey="domains" name={t('Alan adları')} stackId="a" fill="#0891B2" radius={[3, 3, 0, 0]} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          </CardBody></Card>
          <Card><ReportTable headers={[t('Ay'), t('Hizmetler'), t('Alan adları'), t('Toplam'), t('Yenileme')]}
            rows={(data ?? []).map((m) => [m.month, money(m.services), money(m.domains), money(m.total), m.count])} /></Card>
        </div>
      )}
    </>
  )
}

/* ------------------------------------------------------ Annual income */

interface MonthPoint { month: string; income: string; refunds: string; net: string; invoices: number; clients: number }

export function AnnualIncome() {
  const [year, setYear] = useState(new Date().getFullYear())
  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'report', 'annual', year],
    queryFn: () => fetchData<MonthPoint[]>('/admin/reports/annual-income', { year }),
  })
  const years = Array.from({ length: 6 }, (_, i) => new Date().getFullYear() - i)
  const chart = (data ?? []).map((m) => ({ ...m, income: Number(m.income), net: Number(m.net) }))
  const total = (data ?? []).reduce((sum, m) => sum + Number(m.net), 0)
  return (
    <>
      <PageHeader title={t('Yıllık Gelir Raporu')} description={t('Ay ay tahsilat, iade ve net gelir.')}
        actions={<Select value={year} onChange={(event) => setYear(Number(event.target.value))} className="w-28">{years.map((y) => <option key={y} value={y}>{y}</option>)}</Select>} />
      {isLoading ? <LoadingBlock rows={6} /> : (
        <div className="space-y-6">
          <Card><CardHeader title={`${year} — ${t('net')}: ${money(total)}`} /><CardBody>
            <div className="h-64">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={chart} margin={{ top: 5, right: 8, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke={grid} vertical={false} />
                  <XAxis dataKey="month" tick={{ fontSize: 11 }} tickFormatter={(value: string) => value.slice(5)} />
                  <YAxis tick={{ fontSize: 11 }} width={60} />
                  <Tooltip formatter={(value: number) => money(value)} />
                  <Line type="monotone" dataKey="income" name={t('Tahsilat')} stroke="#2563EB" strokeWidth={2} dot={false} />
                  <Line type="monotone" dataKey="net" name={t('Net')} stroke="#16A34A" strokeWidth={2} dot={false} />
                </LineChart>
              </ResponsiveContainer>
            </div>
          </CardBody></Card>
          <Card><ReportTable headers={[t('Ay'), t('Tahsilat'), t('İade'), t('Net'), t('Ödenen fatura'), t('Yeni müşteri')]}
            rows={(data ?? []).map((m) => [m.month, money(m.income), money(m.refunds), money(m.net), m.invoices, m.clients])} /></Card>
        </div>
      )}
    </>
  )
}

/* ------------------------------------------------------ New customers */

interface NewCustomer { id: number; name: string; email: string; country: string; created_at: string; status: string; services: number; orders: number; paid: string; currency: string }

function monthStart() { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-01` }
function today() { return new Date().toISOString().slice(0, 10) }

export function NewCustomers() {
  const [range, setRange] = useState({ from: monthStart(), to: today() })
  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'report', 'new-customers', range],
    queryFn: () => fetchData<NewCustomer[]>('/admin/reports/new-customers', range),
  })
  return (
    <>
      <PageHeader title={t('Yeni Müşteriler')} description={t('Seçilen aralıkta kaydolan müşteriler ve o günden bu yana yaptıkları alışveriş.')} />
      <Card>
        <div className="flex flex-wrap items-end gap-3 border-b border-[var(--border)] p-4">
          <Field label={t('Başlangıç')}><Input type="date" value={range.from} onChange={(event) => setRange({ ...range, from: event.target.value })} /></Field>
          <Field label={t('Bitiş')}><Input type="date" value={range.to} onChange={(event) => setRange({ ...range, to: event.target.value })} /></Field>
          <p className="muted-text pb-2 text-sm">{(data ?? []).length} {t('müşteri')}</p>
        </div>
        {isLoading ? <LoadingBlock rows={5} /> : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead><tr className="border-b border-[var(--border)] text-left"><th className="data-label px-4 py-2">{t('Müşteri')}</th><th className="data-label px-4 py-2">{t('Ülke')}</th><th className="data-label px-4 py-2">{t('Kayıt')}</th><th className="data-label px-4 py-2 text-right">{t('Sipariş')}</th><th className="data-label px-4 py-2 text-right">{t('Hizmet')}</th><th className="data-label px-4 py-2 text-right">{t('Ödeme')}</th></tr></thead>
              <tbody>{(data ?? []).map((c) => (
                <tr key={c.id} className="border-b border-[var(--border)] last:border-0">
                  <td className="px-4 py-2"><Link className="font-medium hover:underline" to={`/admin/clients/${c.id}`}>{c.name}</Link><p className="muted-text text-xs">{c.email}</p></td>
                  <td className="px-4 py-2">{c.country}</td><td className="px-4 py-2 text-sm">{dateTime(c.created_at)}</td>
                  <td className="tabular px-4 py-2 text-right">{c.orders}</td><td className="tabular px-4 py-2 text-right">{c.services}</td><td className="tabular px-4 py-2 text-right">{money(c.paid, c.currency)}</td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
      </Card>
    </>
  )
}

/* ---------------------------------------------------- Ticket feedback */

interface Feedback {
  average: number; count: number; by_rating: Record<string, number>
  by_staff: { admin_id: number; name: string; count: number; average: number }[]
  recent: { id: number; ticket_id: number; rating: number; comment: string; date: string; ticket?: { number: string; subject: string } }[]
}

function Stars({ value }: { value: number }) {
  return <span className="inline-flex gap-0.5">{[1, 2, 3, 4, 5].map((n) => <Star key={n} className={`size-3.5 ${n <= Math.round(value) ? 'fill-[var(--warning)] text-[var(--warning)]' : 'text-[var(--border)]'}`} />)}</span>
}

export function TicketFeedback() {
  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'report', 'feedback'],
    queryFn: () => fetchData<Feedback>('/admin/reports/ticket-feedback'),
  })
  return (
    <>
      <PageHeader title={t('Talep Geri Bildirim Puanları')} description={t('Müşterilerin kapanan taleplere verdiği puanlar; puan en çok yanıtlayan personele yazılır.')} />
      {isLoading || !data ? <LoadingBlock rows={5} /> : (
        <div className="grid gap-6 lg:grid-cols-3">
          <Card><CardHeader title={t('Genel')} /><CardBody className="space-y-3">
            <p className="text-3xl font-semibold">{data.count ? data.average.toFixed(2) : '—'} <span className="muted-text text-base">/ 5</span></p>
            <Stars value={data.average} />
            <p className="muted-text text-sm">{data.count} {t('değerlendirme')}</p>
            <div className="space-y-1">{[5, 4, 3, 2, 1].map((n) => { const c = data.by_rating[String(n)] ?? 0; const pct = data.count ? (c / data.count) * 100 : 0; return (
              <div key={n} className="flex items-center gap-2 text-xs"><span className="w-4">{n}</span><div className="h-2 flex-1 rounded bg-[var(--surface-2)]"><div className="h-2 rounded bg-[var(--warning)]" style={{ width: `${pct}%` }} /></div><span className="w-6 text-right">{c}</span></div>
            ) })}</div>
          </CardBody></Card>
          <Card className="lg:col-span-2"><CardHeader title={t('Personele göre')} /><CardBody className="p-0">
            <ReportTable headers={[t('Personel'), t('Değerlendirme'), t('Ortalama')]} rows={data.by_staff.map((s) => [s.name, s.count, s.average.toFixed(2)])} />
          </CardBody></Card>
          <Card className="lg:col-span-3"><CardHeader title={t('Son değerlendirmeler')} /><CardBody className="space-y-2">
            {data.recent.length === 0 && <p className="muted-text text-sm">{t('Henüz değerlendirme yok.')}</p>}
            {data.recent.map((f) => (
              <div key={f.id} className="flex flex-wrap items-start gap-3 rounded-lg border border-[var(--border)] p-3 text-sm">
                <Stars value={f.rating} />
                <Link className="font-mono text-xs text-[var(--primary)] hover:underline" to={`/admin/tickets/${f.ticket_id}`}>{f.ticket?.number ?? `#${f.ticket_id}`}</Link>
                <span className="flex-1">{f.comment || <span className="muted-text">{t('Yorum yok')}</span>}</span>
                <span className="muted-text text-xs">{dateTime(f.date)}</span>
              </div>
            ))}
          </CardBody></Card>
        </div>
      )}
    </>
  )
}

/* ------------------------------------------------ Batch invoice export */

export function InvoiceExport() {
  const [range, setRange] = useState({ from: monthStart(), to: today(), status: '' })
  const [busy, setBusy] = useState(false)

  // The download carries the session token in a header, so it goes through
  // fetch rather than a plain link.
  const download = async () => {
    setBusy(true)
    try {
      const params = new URLSearchParams({ from: range.from, to: range.to })
      if (range.status) params.set('status', range.status)
      const response = await fetch(`/api/v1/admin/reports/invoice-export?${params}`, {
        headers: { Authorization: `Bearer ${tokens.access ?? ''}` },
      })
      if (!response.ok) {
        const body = await response.json().catch(() => null)
        throw new Error(body?.error?.message ?? t('Dışa aktarım başarısız'))
      }
      const blob = await response.blob()
      const url = URL.createObjectURL(blob)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = `faturalar-${range.from}-${range.to}.zip`
      anchor.click()
      URL.revokeObjectURL(url)
    } catch (error) {
      alert(error instanceof Error ? error.message : t('Dışa aktarım başarısız'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <PageHeader title={t('Toplu Fatura PDF Dışa Aktarımı')} description={t('Bir tarih aralığındaki tüm faturaları tek bir ZIP dosyasında PDF olarak indirin — ay sonu muhasebe teslimi için.')} />
      <Card><CardBody className="max-w-xl space-y-4">
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label={t('Başlangıç')}><Input type="date" value={range.from} onChange={(event) => setRange({ ...range, from: event.target.value })} /></Field>
          <Field label={t('Bitiş')}><Input type="date" value={range.to} onChange={(event) => setRange({ ...range, to: event.target.value })} /></Field>
          <Field label={t('Durum')}>
            <Select value={range.status} onChange={(event) => setRange({ ...range, status: event.target.value })}>
              <option value="">{t('Tümü (taslak hariç)')}</option><option value="paid">{t('Ödendi')}</option><option value="unpaid">{t('Ödenmedi')}</option><option value="cancelled">{t('İptal')}</option>
            </Select>
          </Field>
        </div>
        <Button loading={busy} onClick={download}><Download className="size-4" /> {t('ZIP olarak indir')}</Button>
        <p className="muted-text text-xs">{t('Tek seferde en fazla 1.000 fatura dışa aktarılır.')}</p>
      </CardBody></Card>
    </>
  )
}
