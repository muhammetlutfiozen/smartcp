import { useState } from 'react'
import { Download, FileText, Plus, Trash2 } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { ClientPicker } from '@/components/ClientPicker'
import {
  Badge,
  Button,
  Card,
  Field,
  Input,
  Modal,
  Select,
  Textarea,
  useToast,
  type Tone,
} from '@/components/ui'
import { useCollection } from '@/hooks/useCollection'
import { ApiError, download } from '@/lib/api'
import { date, money } from '@/lib/format'

interface QuoteLine {
  id?: number
  description: string
  quantity: number
  unit_price: string
  taxable: boolean
}

interface Quote {
  id: number
  client_id: number
  number: string
  subject: string
  stage: string
  valid_until: string
  date_created: string
  subtotal: string
  tax: string
  total: string
  currency: string
  proposal: string
  customer_notes: string
  admin_notes: string
  invoice_id: number
  items: QuoteLine[] | null
}

const STAGES: Record<string, { label: string; tone: Tone }> = {
  draft: { label: 'Taslak', tone: 'neutral' },
  delivered: { label: 'İletildi', tone: 'info' },
  on_hold: { label: 'Beklemede', tone: 'warning' },
  accepted: { label: 'Kabul Edildi', tone: 'success' },
  lost: { label: 'Kaybedildi', tone: 'danger' },
  dead: { label: 'Kapandı', tone: 'neutral' },
}

const BLANK: Partial<Quote> & { lines: QuoteLine[] } = {
  client_id: 0,
  subject: '',
  stage: 'draft',
  valid_until: '',
  proposal: '',
  customer_notes: '',
  admin_notes: '',
  currency: 'TRY',
  lines: [{ description: '', quantity: 1, unit_price: '0', taxable: true }],
}

export default function AdminQuotes() {
  const toast = useToast()
  const { rows, loading, save, remove } = useCollection<Quote>('quotes', '/admin/quotes')
  const [editing, setEditing] = useState<(Partial<Quote> & { lines: QuoteLine[] }) | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<Quote | null>(null)

  function open(quote?: Quote) {
    if (!quote) {
      setEditing({ ...BLANK, lines: [...BLANK.lines] })
      return
    }
    setEditing({
      ...quote,
      valid_until: quote.valid_until ? quote.valid_until.slice(0, 10) : '',
      lines:
        quote.items && quote.items.length > 0
          ? (quote.items ?? []).map((item) => ({ ...item }))
          : [{ description: '', quantity: 1, unit_price: '0', taxable: true }],
    })
  }

  async function savePDF(quote: Quote) {
    try {
      await download(`/admin/quotes/${quote.id}/pdf`)
    } catch (error) {
      toast.error('PDF alınamadı', error instanceof ApiError ? error.message : '')
    }
  }

  function submit() {
    if (!editing) return
    if (!editing.client_id) {
      toast.error('Müşteri seçin')
      return
    }
    const { lines, ...quote } = editing
    save.mutate(
      {
        ...quote,
        valid_until: editing.valid_until ? `${editing.valid_until}T00:00:00Z` : undefined,
        lines: lines.filter((line) => line.description.trim() !== ''),
      } as Partial<Quote>,
      { onSuccess: () => setEditing(null) },
    )
  }

  const total = (editing?.lines ?? []).reduce(
    (sum, line) => sum + Number.parseFloat(line.unit_price || '0') * (line.quantity || 1),
    0,
  )

  const columns: Column<Quote>[] = [
    {
      key: 'number',
      header: 'Numara',
      render: (row) => <span className="font-mono text-sm">{row.number}</span>,
    },
    { key: 'subject', header: 'Konu', render: (row) => row.subject || '—' },
    {
      key: 'date_created',
      header: 'Tarih',
      render: (row) => <span className="tabular text-sm">{date(row.date_created)}</span>,
    },
    {
      key: 'valid_until',
      header: 'Geçerlilik',
      render: (row) => <span className="tabular text-sm">{date(row.valid_until)}</span>,
    },
    {
      key: 'total',
      header: 'Tutar',
      align: 'right',
      render: (row) => (
        <span className="tabular font-medium">{money(row.total, row.currency)}</span>
      ),
    },
    {
      key: 'stage',
      header: 'Durum',
      align: 'right',
      render: (row) => {
        const stage = STAGES[row.stage] ?? { label: row.stage, tone: 'neutral' as Tone }
        return <Badge tone={stage.tone}>{stage.label}</Badge>
      },
    },
    {
      key: 'actions',
      header: '',
      align: 'right',
      render: (row) => (
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="sm"
            onClick={(event) => {
              event.stopPropagation()
              void savePDF(row)
            }}
            aria-label={`${row.number} PDF indir`}
          >
            <Download className="size-4" />
          </Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={(event) => {
              event.stopPropagation()
              setConfirmDelete(row)
            }}
            aria-label={`${row.number} teklifini sil`}
          >
            <Trash2 className="size-4" />
          </Button>
        </div>
      ),
    },
  ]

  const setLine = (index: number, patch: Partial<QuoteLine>) =>
    setEditing((current) =>
      current
        ? {
            ...current,
            lines: (current.lines ?? []).map((line, i) => (i === index ? { ...line, ...patch } : line)),
          }
        : current,
    )

  return (
    <>
      <PageHeader
        title="Teklifler"
        description="Müşterilere iletilen fiyat teklifleri (proforma)."
        actions={
          <Button onClick={() => open()}>
            <Plus className="size-4" /> Yeni teklif
          </Button>
        }
      />

      <Card>
        <DataTable
          columns={columns}
          rows={rows}
          loading={loading}
          rowKey={(row) => row.id}
          onRowClick={open}
          empty={{
            title: 'Teklif yok',
            description: 'İlk teklifi oluşturarak satış sürecini başlatın.',
          }}
        />
      </Card>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? `Teklif ${editing.number}` : 'Yeni teklif'}
        size="lg"
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              Vazgeç
            </Button>
            <Button loading={save.isPending} onClick={submit}>
              Kaydet
            </Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label="Müşteri" htmlFor="q-client" required>
              <ClientPicker
                id="q-client"
                value={editing.client_id ?? 0}
                onChange={(clientID) => setEditing({ ...editing, client_id: clientID })}
              />
            </Field>

            <div className="grid gap-4 sm:grid-cols-3">
              <Field label="Konu" htmlFor="q-subject" className="sm:col-span-2">
                <Input
                  id="q-subject"
                  value={editing.subject ?? ''}
                  onChange={(event) => setEditing({ ...editing, subject: event.target.value })}
                />
              </Field>
              <Field label="Aşama" htmlFor="q-stage">
                <Select
                  id="q-stage"
                  value={editing.stage ?? 'draft'}
                  onChange={(event) => setEditing({ ...editing, stage: event.target.value })}
                >
                  {Object.entries(STAGES).map(([key, stage]) => (
                    <option key={key} value={key}>
                      {stage.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Geçerlilik tarihi" htmlFor="q-valid">
                <Input
                  id="q-valid"
                  type="date"
                  value={editing.valid_until ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, valid_until: event.target.value })
                  }
                />
              </Field>
              <Field label="Para birimi" htmlFor="q-currency">
                <Input
                  id="q-currency"
                  value={editing.currency ?? 'TRY'}
                  onChange={(event) => setEditing({ ...editing, currency: event.target.value })}
                />
              </Field>
            </div>

            <fieldset className="space-y-2">
              <legend className="data-label mb-1">Kalemler</legend>
              {(editing.lines ?? []).map((line, index) => (
                <div key={index} className="flex flex-wrap items-end gap-2">
                  <div className="min-w-40 flex-1">
                    <label htmlFor={`ql-desc-${index}`} className="sr-only">
                      {index + 1}. kalem açıklaması
                    </label>
                    <Input
                      id={`ql-desc-${index}`}
                      value={line.description}
                      onChange={(event) => setLine(index, { description: event.target.value })}
                      placeholder="Açıklama"
                    />
                  </div>
                  <div className="w-20">
                    <label htmlFor={`ql-qty-${index}`} className="sr-only">
                      {index + 1}. kalem adedi
                    </label>
                    <Input
                      id={`ql-qty-${index}`}
                      type="number"
                      min={1}
                      value={line.quantity}
                      onChange={(event) =>
                        setLine(index, { quantity: Number(event.target.value) })
                      }
                    />
                  </div>
                  <div className="w-32">
                    <label htmlFor={`ql-price-${index}`} className="sr-only">
                      {index + 1}. kalem birim fiyatı
                    </label>
                    <Input
                      id={`ql-price-${index}`}
                      value={line.unit_price}
                      onChange={(event) => setLine(index, { unit_price: event.target.value })}
                      placeholder="0.00"
                    />
                  </div>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      setEditing({
                        ...editing,
                        lines: editing.lines.filter((_, i) => i !== index),
                      })
                    }
                    aria-label={`${index + 1}. kalemi sil`}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </div>
              ))}
              <Button
                variant="secondary"
                size="sm"
                onClick={() =>
                  setEditing({
                    ...editing,
                    lines: [
                      ...editing.lines,
                      { description: '', quantity: 1, unit_price: '0', taxable: true },
                    ],
                  })
                }
              >
                <Plus className="size-4" /> Kalem ekle
              </Button>
              <p className="muted-text text-sm">
                Ara toplam: <span className="tabular">{money(total, editing.currency)}</span> ·
                vergi kaydederken hesaplanır.
              </p>
            </fieldset>

            <Field label="Teklif metni" htmlFor="q-proposal">
              <Textarea
                id="q-proposal"
                rows={3}
                value={editing.proposal ?? ''}
                onChange={(event) => setEditing({ ...editing, proposal: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Müşteri notu" htmlFor="q-cnotes">
                <Textarea
                  id="q-cnotes"
                  rows={2}
                  value={editing.customer_notes ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, customer_notes: event.target.value })
                  }
                />
              </Field>
              <Field label="Dahili not" htmlFor="q-anotes">
                <Textarea
                  id="q-anotes"
                  rows={2}
                  value={editing.admin_notes ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, admin_notes: event.target.value })
                  }
                />
              </Field>
            </div>
          </div>
        )}
      </Modal>

      <Modal
        open={!!confirmDelete}
        onClose={() => setConfirmDelete(null)}
        title="Teklifi sil"
        description={confirmDelete ? `${confirmDelete.number} kalıcı olarak silinecek.` : undefined}
        footer={
          confirmDelete && (
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setConfirmDelete(null)}>
                Vazgeç
              </Button>
              <Button
                variant="danger"
                loading={remove.isPending}
                onClick={() =>
                  remove.mutate(confirmDelete.id, { onSuccess: () => setConfirmDelete(null) })
                }
              >
                Sil
              </Button>
            </div>
          )
        }
      >
        <p className="text-sm">
          <FileText className="mr-1 inline size-4" />
          Bu işlem geri alınamaz.
        </p>
      </Modal>
    </>
  )
}
