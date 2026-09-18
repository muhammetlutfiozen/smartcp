import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { date, dateTime, money } from '@/lib/format'
import { t } from '@/i18n'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { ClientPicker } from '@/components/ClientPicker'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Button, Card, CardBody, CardHeader, Field, Input, LoadingBlock, Modal, Select, Textarea, useToast } from '@/components/ui'

/* ------------------------------------------------------ Invoice totals */

interface Totals {
  year: number
  by_status: { status: string; count: number; total: string; paid: string; outstanding: string }[]
  by_currency: { currency: string; count: number; total: string; paid: string }[]
  by_month: { month: string; issued_count: number; issued_total: string; paid_count: number; paid_total: string }[]
}

const STATUS_LABELS: Record<string, string> = {
  paid: t('Ödendi'), unpaid: t('Ödenmedi'), draft: 'Taslak', cancelled: t('İptal'), refunded: t('İade'),
  collections: 'Tahsilatta', payment_pending: t('Ödeme bekleniyor'),
}

/** InvoiceTotals is the accountant's view: how much is invoiced, paid and
 *  outstanding, by status, currency and month. */
export function InvoiceTotals() {
  const [year, setYear] = useState(new Date().getFullYear())
  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'invoice-totals', year],
    queryFn: () => fetchData<Totals>('/admin/reports/invoice-totals', { year }),
  })
  const years = Array.from({ length: 6 }, (_, i) => new Date().getFullYear() - i)

  return (
    <>
      <PageHeader title={t('Fatura Toplamları')} description={t('Duruma, para birimine ve aya göre kesilen ve tahsil edilen tutarlar.')} />
      {isLoading || !data ? <LoadingBlock rows={6} /> : (
        <div className="space-y-6">
          <div className="grid gap-6 lg:grid-cols-2">
            <Card>
              <CardHeader title={t('Duruma göre')} />
              <CardBody className="overflow-x-auto p-0">
                <table className="w-full text-sm">
                  <thead><tr className="border-b border-[var(--border)] text-left"><th className="data-label px-4 py-2">{t('Durum')}</th><th className="data-label px-4 py-2 text-right">{t('Adet')}</th><th className="data-label px-4 py-2 text-right">{t('Toplam')}</th><th className="data-label px-4 py-2 text-right">{t('Açık')}</th></tr></thead>
                  <tbody>{data.by_status.map((row) => (
                    <tr key={row.status} className="border-b border-[var(--border)] last:border-0"><td className="px-4 py-2">{t(STATUS_LABELS[row.status] ?? row.status)}</td><td className="tabular px-4 py-2 text-right">{row.count}</td><td className="tabular px-4 py-2 text-right">{money(row.total)}</td><td className="tabular px-4 py-2 text-right">{money(row.outstanding)}</td></tr>
                  ))}</tbody>
                </table>
              </CardBody>
            </Card>
            <Card>
              <CardHeader title={t('Para birimine göre')} />
              <CardBody className="overflow-x-auto p-0">
                <table className="w-full text-sm">
                  <thead><tr className="border-b border-[var(--border)] text-left"><th className="data-label px-4 py-2">{t('Para birimi')}</th><th className="data-label px-4 py-2 text-right">{t('Adet')}</th><th className="data-label px-4 py-2 text-right">{t('Kesilen')}</th><th className="data-label px-4 py-2 text-right">{t('Tahsil edilen')}</th></tr></thead>
                  <tbody>{data.by_currency.map((row) => (
                    <tr key={row.currency} className="border-b border-[var(--border)] last:border-0"><td className="px-4 py-2 font-mono">{row.currency}</td><td className="tabular px-4 py-2 text-right">{row.count}</td><td className="tabular px-4 py-2 text-right">{money(row.total, row.currency)}</td><td className="tabular px-4 py-2 text-right">{money(row.paid, row.currency)}</td></tr>
                  ))}</tbody>
                </table>
              </CardBody>
            </Card>
          </div>
          <Card>
            <CardHeader title={t('Aylık')} action={<Select value={year} onChange={(event) => setYear(Number(event.target.value))} className="w-28">{years.map((y) => <option key={y} value={y}>{y}</option>)}</Select>} />
            <CardBody className="overflow-x-auto p-0">
              <table className="w-full text-sm">
                <thead><tr className="border-b border-[var(--border)] text-left"><th className="data-label px-4 py-2">{t('Ay')}</th><th className="data-label px-4 py-2 text-right">{t('Kesilen adet')}</th><th className="data-label px-4 py-2 text-right">{t('Kesilen tutar')}</th><th className="data-label px-4 py-2 text-right">{t('Ödenen adet')}</th><th className="data-label px-4 py-2 text-right">{t('Ödenen tutar')}</th></tr></thead>
                <tbody>{data.by_month.map((row) => (
                  <tr key={row.month} className="border-b border-[var(--border)] last:border-0"><td className="px-4 py-2 font-mono">{row.month}</td><td className="tabular px-4 py-2 text-right">{row.issued_count}</td><td className="tabular px-4 py-2 text-right">{money(row.issued_total)}</td><td className="tabular px-4 py-2 text-right">{row.paid_count}</td><td className="tabular px-4 py-2 text-right">{money(row.paid_total)}</td></tr>
                ))}</tbody>
              </table>
            </CardBody>
          </Card>
        </div>
      )}
    </>
  )
}

/* ------------------------------------------------------ Billable items */

interface BillableItem {
  id: number
  client_id: number
  description: string
  amount: string
  quantity: number
  unit_amount: string
  due_date: string
  invoice_id: number
  invoice_action: string
  recur: number
  recur_cycle: string
  taxed: boolean
  currency: string
}

/** BillableItems queues ad-hoc charges (a repair, an hour of consulting) for
 *  the next invoice run. */
export function BillableItems() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const state = useListState('-id')
  const { rows, meta, loading } = useList<BillableItem>('admin-billable', '/admin/billable-items', state)
  const [editing, setEditing] = useState<Partial<BillableItem> | null>(null)

  const refresh = () => void queryClient.invalidateQueries({ queryKey: ['admin-billable'] })
  const save = useMutation({
    mutationFn: (item: Partial<BillableItem>) => api.post('/admin/billable-items', item),
    onSuccess: () => { toast.success(t('Kaydedildi')); setEditing(null); refresh() },
    onError: (error) => toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })
  const remove = useMutation({
    mutationFn: (id: number) => api.delete(`/admin/billable-items/${id}`),
    onSuccess: refresh,
  })

  const columns: Column<BillableItem>[] = [
    { key: 'description', header: t('Açıklama'), render: (row) => <span className="font-medium">{row.description}</span> },
    { key: 'client', header: t('Müşteri'), render: (row) => <Link className="hover:underline" to={`/admin/clients/${row.client_id}`}>#{row.client_id}</Link> },
    { key: 'amount', header: t('Tutar'), align: 'right', render: (row) => <span className="tabular">{money(row.amount, row.currency)}</span> },
    { key: 'due_date', header: t('Vade'), sortable: true, render: (row) => <span className="text-sm">{date(row.due_date)}</span> },
    { key: 'invoice_action', header: t('İşlem'), render: (row) => <Badge tone={row.invoice_id ? 'success' : 'neutral'}>{row.invoice_id ? t('Faturalandı') : t(ACTION_LABELS[row.invoice_action] ?? row.invoice_action)}</Badge> },
    { key: 'actions', header: '', align: 'right', render: (row) => (
      <div className="flex justify-end gap-1">
        <Button variant="ghost" size="sm" onClick={() => setEditing(row)}>{t('Düzenle')}</Button>
        <Button variant="ghost" size="sm" aria-label={t('Sil')} onClick={() => remove.mutate(row.id)}><Trash2 className="size-4" /></Button>
      </div>
    ) },
  ]

  return (
    <>
      <PageHeader title={t('Faturalandırılabilir Öğeler')} description={t('Bir sonraki fatura koşusunda müşteriye yansıyacak tek seferlik ya da yinelenen ek ücretler.')}
        actions={<Button onClick={() => setEditing({ quantity: 1, invoice_action: 'next_cron', due_date: new Date().toISOString().slice(0, 10), taxed: true })}><Plus className="size-4" /> {t('Öğe ekle')}</Button>} />
      <Card>
        <DataTable columns={columns} rows={rows} loading={loading} meta={meta} onPageChange={state.setPage} sort={state.sort} onSortChange={state.setSort} rowKey={(row) => row.id} empty={{ title: t('Bekleyen öğe yok') }} dense />
      </Card>
      {editing && (
        <Modal open onClose={() => setEditing(null)} title={editing.id ? t('Öğeyi düzenle') : t('Faturalandırılabilir öğe')}
          footer={<><Button variant="outline" onClick={() => setEditing(null)}>{t('Vazgeç')}</Button><Button loading={save.isPending} onClick={() => save.mutate({ ...editing, amount: String(Number(editing.unit_amount ?? 0) * (editing.quantity ?? 1)) })}>{t('Kaydet')}</Button></>}>
          <div className="space-y-3">
            <Field label={t('Müşteri')} required><ClientPicker value={editing.client_id ?? 0} onChange={(id) => setEditing({ ...editing, client_id: id })} /></Field>
            <Field label={t('Açıklama')} required><Textarea rows={2} value={editing.description ?? ''} onChange={(event) => setEditing({ ...editing, description: event.target.value })} /></Field>
            <div className="grid gap-3 sm:grid-cols-3">
              <Field label={t('Birim tutar')}><Input type="number" step="0.01" value={editing.unit_amount ?? ''} onChange={(event) => setEditing({ ...editing, unit_amount: event.target.value })} /></Field>
              <Field label={t('Adet')}><Input type="number" min={1} value={editing.quantity ?? 1} onChange={(event) => setEditing({ ...editing, quantity: Number(event.target.value) })} /></Field>
              <Field label={t('Vade')}><Input type="date" value={(editing.due_date ?? '').slice(0, 10)} onChange={(event) => setEditing({ ...editing, due_date: event.target.value })} /></Field>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <Field label={t('Fatura işlemi')}>
                <Select value={editing.invoice_action ?? 'next_cron'} onChange={(event) => setEditing({ ...editing, invoice_action: event.target.value })}>
                  {Object.entries(ACTION_LABELS).map(([key, label]) => <option key={key} value={key}>{t(label)}</option>)}
                </Select>
              </Field>
              <Field label={t('Yineleme')}>
                <Select value={editing.recur_cycle ?? ''} onChange={(event) => setEditing({ ...editing, recur_cycle: event.target.value, recur: event.target.value ? 1 : 0 })}>
                  <option value="">{t('Tek seferlik')}</option>
                  <option value="monthly">{t('Her ay')}</option>
                  <option value="quarterly">{t('3 ayda bir')}</option>
                  <option value="annually">{t('Her yıl')}</option>
                </Select>
              </Field>
            </div>
          </div>
        </Modal>
      )}
    </>
  )
}

const ACTION_LABELS: Record<string, string> = {
  next_cron: t('Sonraki fatura koşusu'), next_invoice: 'Sonraki faturaya ekle',
  duedate: 'Vade tarihinde faturala', invoice_now: 'Hemen faturala',
}

/* ---------------------------------------------------------- Disputes */

interface Dispute {
  id: number
  gateway: string
  invoice_id: number
  transaction_id: string
  amount: string
  currency: string
  reason: string
  status: string
  notes: string
  opened_at: string
  resolved_at: string | null
  client?: { id: number; first_name: string; last_name: string; company_name: string }
  invoice?: { number: string }
}

const DISPUTE_TONES: Record<string, 'warning' | 'success' | 'danger' | 'neutral'> = { open: 'warning', won: 'success', lost: 'danger', withdrawn: 'neutral' }
const DISPUTE_LABELS: Record<string, string> = { open: t('Açık'), won: t('Kazanıldı'), lost: 'Kaybedildi', withdrawn: t('Geri çekildi') }

/** Disputes lists chargebacks the gateways reported and lets staff record
 *  how each case ended. */
export function Disputes() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const state = useListState('-opened_at')
  const { rows, meta, loading } = useList<Dispute>('admin-disputes', '/admin/disputes', state)
  const [editing, setEditing] = useState<Dispute | null>(null)
  const [form, setForm] = useState({ status: 'open', notes: '' })

  const update = useMutation({
    mutationFn: () => api.post(`/admin/disputes/${editing?.id}`, form),
    onSuccess: () => { toast.success(t('Anlaşmazlık güncellendi')); setEditing(null); void queryClient.invalidateQueries({ queryKey: ['admin-disputes'] }) },
    onError: (error) => toast.error(t('Güncellenemedi'), error instanceof ApiError ? error.message : ''),
  })

  const columns: Column<Dispute>[] = [
    { key: 'opened_at', header: t('Açılış'), sortable: true, render: (row) => <span className="text-sm">{dateTime(row.opened_at)}</span> },
    { key: 'invoice', header: t('Fatura'), render: (row) => row.invoice_id ? <Link className="font-mono text-sm text-[var(--primary)] hover:underline" to={`/admin/invoices/${row.invoice_id}`}>{row.invoice?.number ?? `#${row.invoice_id}`}</Link> : '—' },
    { key: 'client', header: t('Müşteri'), render: (row) => row.client ? <Link className="hover:underline" to={`/admin/clients/${row.client.id}`}>{row.client.company_name || `${row.client.first_name} ${row.client.last_name}`}</Link> : '—' },
    { key: 'gateway', header: t('Yöntem'), render: (row) => <span className="font-mono text-xs">{row.gateway}</span> },
    { key: 'amount', header: t('Tutar'), sortable: true, align: 'right', render: (row) => <span className="tabular">{money(row.amount, row.currency)}</span> },
    { key: 'status', header: t('Durum'), sortable: true, render: (row) => <Badge tone={DISPUTE_TONES[row.status] ?? 'neutral'} dot>{t(DISPUTE_LABELS[row.status] ?? row.status)}</Badge> },
    { key: 'actions', header: '', align: 'right', render: (row) => <Button variant="ghost" size="sm" onClick={() => { setEditing(row); setForm({ status: row.status, notes: row.notes }) }}>{t('İşle')}</Button> },
  ]

  return (
    <>
      <PageHeader title={t('Anlaşmazlıklar')} description={t('Ödeme sağlayıcılarından gelen ters ibraz (chargeback) bildirimleri.')} />
      <Card>
        <div className="border-b border-[var(--border)] p-4">
          <Select value={state.filters.status ?? ''} onChange={(event) => state.setFilter('status', event.target.value)} className="w-48">
            <option value="">{t('Tümü')}</option>
            {Object.entries(DISPUTE_LABELS).map(([key, label]) => <option key={key} value={key}>{t(label)}</option>)}
          </Select>
        </div>
        <DataTable columns={columns} rows={rows} loading={loading} meta={meta} onPageChange={state.setPage} sort={state.sort} onSortChange={state.setSort} rowKey={(row) => row.id} empty={{ title: t('Anlaşmazlık yok'), description: t('Ödeme sağlayıcısı bir ters ibraz bildirdiğinde burada listelenir.') }} dense />
      </Card>
      {editing && (
        <Modal open onClose={() => setEditing(null)} title={t('Anlaşmazlığı işle')} description={`${editing.gateway} · ${editing.transaction_id}`}
          footer={<><Button variant="outline" onClick={() => setEditing(null)}>{t('Vazgeç')}</Button><Button loading={update.isPending} onClick={() => update.mutate()}>{t('Kaydet')}</Button></>}>
          <div className="space-y-3">
            <p className="text-sm"><span className="muted-text">{t('Sebep')}:</span> {editing.reason || '—'}</p>
            <Field label={t('Sonuç')}>
              <Select value={form.status} onChange={(event) => setForm({ ...form, status: event.target.value })}>
                {Object.entries(DISPUTE_LABELS).map(([key, label]) => <option key={key} value={key}>{t(label)}</option>)}
              </Select>
            </Field>
            <Field label={t('Notlar')}><Textarea rows={4} value={form.notes} onChange={(event) => setForm({ ...form, notes: event.target.value })} /></Field>
          </div>
        </Modal>
      )}
    </>
  )
}

/* ------------------------------------------------------- Gateway log */

interface GatewayLogRow {
  id: number
  gateway: string
  event: string
  invoice_id: number
  reference: string
  amount: string
  status: string
  message: string
  payload: string
  ip_address: string
  received_at: string
}

/** GatewayLog shows every callback a payment gateway sent, with the raw body,
 *  which is where a missing payment is traced. */
export function GatewayLog() {
  const state = useListState('-received_at')
  const { rows, meta, loading } = useList<GatewayLogRow>('admin-gateway-log', '/admin/logs/gateway', state)
  const [open, setOpen] = useState<GatewayLogRow | null>(null)

  const columns: Column<GatewayLogRow>[] = [
    { key: 'received_at', header: t('Zaman'), sortable: true, render: (row) => <span className="text-sm">{dateTime(row.received_at)}</span> },
    { key: 'gateway', header: t('Yöntem'), sortable: true, render: (row) => <span className="font-mono text-xs">{row.gateway}</span> },
    { key: 'event', header: t('Olay'), render: (row) => <span className="font-mono text-xs">{row.event || '—'}</span> },
    { key: 'invoice', header: t('Fatura'), render: (row) => row.invoice_id ? <Link className="text-[var(--primary)] hover:underline" to={`/admin/invoices/${row.invoice_id}`}>#{row.invoice_id}</Link> : '—' },
    { key: 'amount', header: t('Tutar'), align: 'right', render: (row) => <span className="tabular text-sm">{row.amount || '—'}</span> },
    { key: 'status', header: t('Durum'), sortable: true, render: (row) => <Badge tone={row.status === 'success' ? 'success' : row.status === 'failed' ? 'danger' : 'neutral'}>{row.status}</Badge> },
    { key: 'actions', header: '', align: 'right', render: (row) => <Button variant="ghost" size="sm" onClick={() => setOpen(row)}>{t('Ayrıntı')}</Button> },
  ]

  return (
    <>
      <PageHeader title={t('Gateway Günlüğü')} description={t('Ödeme sağlayıcılarından gelen her geri çağrı, ham gövdesiyle.')} />
      <Card>
        <div className="border-b border-[var(--border)] p-4">
          <Input type="search" placeholder={t('Referans, yöntem veya mesaj…')} value={state.search} onChange={(event) => state.setSearch(event.target.value)} />
        </div>
        <DataTable columns={columns} rows={rows} loading={loading} meta={meta} onPageChange={state.setPage} sort={state.sort} onSortChange={state.setSort} rowKey={(row) => row.id} empty={{ title: t('Kayıt yok') }} dense />
      </Card>
      {open && (
        <Modal open onClose={() => setOpen(null)} size="lg" title={`${open.gateway} · ${dateTime(open.received_at)}`} description={open.message} footer={<Button variant="outline" onClick={() => setOpen(null)}>{t('Kapat')}</Button>}>
          <p className="muted-text mb-2 text-xs">{t('IP')}: {open.ip_address || '—'} · {t('Referans')}: {open.reference || '—'}</p>
          <pre className="max-h-96 overflow-auto rounded-lg bg-[var(--surface-2)] p-3 text-xs">{open.payload || t('(boş gövde)')}</pre>
        </Modal>
      )}
    </>
  )
}
