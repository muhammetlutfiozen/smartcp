import { useTabParam } from '@/hooks/useTabParam'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Plus, Trash2 } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { ClientPicker } from '@/components/ClientPicker'
import { useList, useListState } from '@/hooks/useList'
import { useCollection } from '@/hooks/useCollection'
import {
  Badge, Button, Card, Checkbox, Field, Input, Modal, Select, Tabs, Textarea, useToast,
} from '@/components/ui'
import { date, daysUntil, money } from '@/lib/format'
import { status } from '@/lib/status'

interface Invoice {
  id: number
  number: string
  status: string
  invoice_date: string
  due_date: string
  total: string
  amount_paid: string
  currency: string
  payment_method: string
  client?: { first_name: string; last_name: string; company_name: string }
}

export default function AdminInvoices() {
  const [tab, setTab] = useTabParam('invoices')

  return (
    <>
      <PageHeader
        title="Faturalar"
        description="Tüm fatura ve tahsilat durumu, bir sonraki faturaya eklenecek kalemler."
      />
      <Card>
        <Tabs
          tabs={[
            { id: 'invoices', label: 'Faturalar' },
            { id: 'kalemler', label: 'Faturalanabilir kalemler' },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'invoices' ? <InvoiceList /> : <BillableItems />}
      </Card>
    </>
  )
}

function InvoiceList() {
  const navigate = useNavigate()
  const state = useListState('-invoice_date')
  const { rows, meta, loading } = useList<Invoice>('admin-invoices', '/admin/invoices', state)

  const columns: Column<Invoice>[] = [
    {
      key: 'number',
      header: 'Fatura',
      sortable: true,
      render: (row) => (
        <div className="min-w-0">
          <p className="font-mono text-sm">{row.number}</p>
          <p className="muted-text truncate text-xs">
            {row.client?.company_name || `${row.client?.first_name ?? ''} ${row.client?.last_name ?? ''}`}
          </p>
        </div>
      ),
    },
    {
      key: 'invoice_date',
      header: 'Tarih',
      sortable: true,
      render: (row) => <span className="tabular text-sm">{date(row.invoice_date)}</span>,
    },
    {
      key: 'due_date',
      header: 'Vade',
      sortable: true,
      render: (row) => {
        const remaining = daysUntil(row.due_date)
        const overdue = row.status === 'unpaid' && remaining !== null && remaining < 0
        return (
          <span className={overdue ? 'tabular text-sm text-[var(--danger)]' : 'tabular text-sm'}>
            {date(row.due_date)}
          </span>
        )
      },
    },
    {
      key: 'payment_method',
      header: 'Yöntem',
      render: (row) => <span className="muted-text text-sm">{row.payment_method || '—'}</span>,
    },
    {
      key: 'total',
      header: 'Tutar',
      sortable: true,
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm font-medium">{money(row.total, row.currency)}</span>
      ),
    },
    {
      key: 'status',
      header: 'Durum',
      sortable: true,
      align: 'right',
      render: (row) => {
        const info = status('invoice', row.status)
        return <Badge tone={info.tone}>{info.label}</Badge>
      },
    },
  ]

  return (
    <>
      <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[16rem] flex-1">
            <label htmlFor="inv-search" className="sr-only">
              Fatura ara
            </label>
            <Input
              id="inv-search"
              type="search"
              placeholder="Fatura numarası…"
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-48">
            <label htmlFor="inv-status" className="sr-only">
              Duruma göre filtrele
            </label>
            <Select
              id="inv-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">Tüm faturalar</option>
              <option value="unpaid">Ödenmemiş</option>
              <option value="overdue">Vadesi geçmiş</option>
              <option value="paid">Ödenmiş</option>
              <option value="cancelled">İptal</option>
              <option value="refunded">İade</option>
              <option value="collections">Tahsilatta</option>
            </Select>
          </div>
        </div>

        <DataTable
          columns={columns}
          rows={rows}
          loading={loading}
          meta={meta}
          onPageChange={state.setPage}
          sort={state.sort}
          onSortChange={state.setSort}
          rowKey={(row) => row.id}
          onRowClick={(row) => navigate(`/admin/invoices/${row.id}`)}
          empty={{ title: 'Fatura bulunamadı' }}
          dense
        />
    </>
  )
}

interface BillableItem {
  id: number
  client_id: number
  description: string
  quantity: number
  unit_amount: string
  hours: string
  due_date: string
  invoice_id: number
  invoice_action: string
  taxed: boolean
  currency: string
}

const ACTIONS: Record<string, string> = {
  next_invoice: 'Sonraki faturaya ekle',
  next_cron: 'Bir sonraki otomasyonda faturala',
  due_date: 'Vade tarihinde faturala',
  recur: 'Yinelenen kalem',
}

const BLANK_ITEM: Partial<BillableItem> = {
  client_id: 0,
  description: '',
  quantity: 1,
  unit_amount: '0',
  hours: '0',
  due_date: '',
  invoice_action: 'next_invoice',
  taxed: true,
  currency: 'TRY',
}

/** BillableItems are one-off charges queued onto a client's next invoice. */
function BillableItems() {
  const toast = useToast()
  const { rows, loading, save, remove } = useCollection<BillableItem>(
    'billable-items',
    '/admin/billable-items',
  )
  const [editing, setEditing] = useState<Partial<BillableItem> | null>(null)

  function submit() {
    if (!editing?.client_id) {
      toast.error('Müşteri seçin')
      return
    }
    save.mutate(
      {
        ...editing,
        quantity: Number(editing.quantity) || 1,
        due_date: editing.due_date ? `${editing.due_date}T00:00:00Z` : undefined,
      } as Partial<BillableItem>,
      { onSuccess: () => setEditing(null) },
    )
  }

  const columns: Column<BillableItem>[] = [
    { key: 'description', header: 'Açıklama', render: (row) => row.description || '—' },
    {
      key: 'quantity',
      header: 'Adet',
      align: 'right',
      render: (row) => <span className="tabular text-sm">{row.quantity}</span>,
    },
    {
      key: 'unit_amount',
      header: 'Birim',
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm">{money(row.unit_amount, row.currency)}</span>
      ),
    },
    {
      key: 'due_date',
      header: 'Vade',
      render: (row) => <span className="tabular text-sm">{date(row.due_date)}</span>,
    },
    {
      key: 'invoice_action',
      header: 'Faturalama',
      render: (row) => (
        <span className="muted-text text-sm">
          {ACTIONS[row.invoice_action] ?? row.invoice_action}
        </span>
      ),
    },
    {
      key: 'invoice_id',
      header: 'Durum',
      align: 'right',
      render: (row) =>
        row.invoice_id > 0 ? (
          <Badge tone="success">Faturalandı</Badge>
        ) : (
          <Badge tone="warning">Bekliyor</Badge>
        ),
    },
    {
      key: 'actions',
      header: '',
      align: 'right',
      render: (row) => (
        <Button
          variant="ghost"
          size="sm"
          onClick={(event) => {
            event.stopPropagation()
            remove.mutate(row.id)
          }}
          aria-label="Kalemi sil"
        >
          <Trash2 className="size-4" />
        </Button>
      ),
    },
  ]

  return (
    <>
      <div className="flex justify-end border-b border-[var(--border)] p-4">
        <Button size="sm" onClick={() => setEditing({ ...BLANK_ITEM })}>
          <Plus className="size-4" /> Kalem ekle
        </Button>
      </div>

      <DataTable
        columns={columns}
        rows={rows}
        loading={loading}
        rowKey={(row) => row.id}
        onRowClick={(row) =>
          setEditing({ ...row, due_date: row.due_date ? row.due_date.slice(0, 10) : '' })
        }
        empty={{
          title: 'Bekleyen kalem yok',
          description: 'Tek seferlik ücretler burada bir sonraki faturayı bekler.',
        }}
        dense
      />

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? 'Kalemi düzenle' : 'Faturalanabilir kalem'}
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
            <Field label="Müşteri" htmlFor="bi-client" required>
              <ClientPicker
                id="bi-client"
                value={editing.client_id ?? 0}
                onChange={(clientID) => setEditing({ ...editing, client_id: clientID })}
              />
            </Field>
            <Field label="Açıklama" htmlFor="bi-desc" required>
              <Textarea
                id="bi-desc"
                rows={2}
                value={editing.description ?? ''}
                onChange={(event) => setEditing({ ...editing, description: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-3">
              <Field label="Adet" htmlFor="bi-qty">
                <Input
                  id="bi-qty"
                  type="number"
                  min={1}
                  value={editing.quantity ?? 1}
                  onChange={(event) =>
                    setEditing({ ...editing, quantity: Number(event.target.value) })
                  }
                />
              </Field>
              <Field label="Birim tutar" htmlFor="bi-amount">
                <Input
                  id="bi-amount"
                  value={editing.unit_amount ?? '0'}
                  onChange={(event) =>
                    setEditing({ ...editing, unit_amount: event.target.value })
                  }
                />
              </Field>
              <Field label="Para birimi" htmlFor="bi-currency">
                <Input
                  id="bi-currency"
                  value={editing.currency ?? 'TRY'}
                  onChange={(event) => setEditing({ ...editing, currency: event.target.value })}
                />
              </Field>
              <Field label="Vade" htmlFor="bi-due">
                <Input
                  id="bi-due"
                  type="date"
                  value={editing.due_date ?? ''}
                  onChange={(event) => setEditing({ ...editing, due_date: event.target.value })}
                />
              </Field>
              <Field label="Faturalama" htmlFor="bi-action" className="sm:col-span-2">
                <Select
                  id="bi-action"
                  value={editing.invoice_action ?? 'next_invoice'}
                  onChange={(event) =>
                    setEditing({ ...editing, invoice_action: event.target.value })
                  }
                >
                  {Object.entries(ACTIONS).map(([key, label]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
            <Checkbox
              label="Vergiye tabi"
              checked={editing.taxed ?? true}
              onChange={(event) => setEditing({ ...editing, taxed: event.target.checked })}
            />
          </div>
        )}
      </Modal>
    </>
  )
}
