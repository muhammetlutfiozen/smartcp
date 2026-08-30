import { useNavigate } from 'react-router-dom'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Input, Select } from '@/components/ui'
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
}

export default function ClientInvoices() {
  const navigate = useNavigate()
  const state = useListState('-invoice_date')
  const { rows, meta, loading } = useList<Invoice>('client-invoices', '/client/invoices', state)

  const columns: Column<Invoice>[] = [
    {
      key: 'number',
      header: 'Fatura no',
      sortable: true,
      render: (row) => <span className="font-mono text-sm">{row.number}</span>,
    },
    {
      key: 'invoice_date',
      header: 'Tarih',
      sortable: true,
      render: (row) => <span className="tabular text-sm">{date(row.invoice_date)}</span>,
    },
    {
      key: 'due_date',
      header: 'Son ödeme',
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
      <PageHeader title="Faturalarım" description="Tüm fatura ve ödeme geçmişiniz." />
      <Card>
        <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[14rem] flex-1">
            <label htmlFor="invoice-search" className="sr-only">
              Fatura numarası ara
            </label>
            <Input
              id="invoice-search"
              type="search"
              placeholder="Fatura no ara…"
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="invoice-status" className="sr-only">
              Duruma göre filtrele
            </label>
            <Select
              id="invoice-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">Tüm faturalar</option>
              <option value="unpaid">Ödenmemiş</option>
              <option value="overdue">Vadesi geçmiş</option>
              <option value="paid">Ödenmiş</option>
              <option value="cancelled">İptal</option>
              <option value="refunded">İade</option>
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
          onRowClick={(row) => navigate(`/panel/faturalar/${row.id}`)}
          empty={{ title: 'Fatura bulunamadı' }}
        />
      </Card>
    </>
  )
}
