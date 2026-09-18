import { useNavigate } from 'react-router-dom'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Input, Select } from '@/components/ui'
import { date, daysUntil, money } from '@/lib/format'
import { status } from '@/lib/status'
import { t } from '@/i18n'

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
      header: t('Fatura no'),
      sortable: true,
      render: (row) => <span className="font-mono text-sm">{row.number}</span>,
    },
    {
      key: 'invoice_date',
      header: t('Tarih'),
      sortable: true,
      render: (row) => <span className="tabular text-sm">{date(row.invoice_date)}</span>,
    },
    {
      key: 'due_date',
      header: t('Son ödeme'),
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
      header: t('Tutar'),
      sortable: true,
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm font-medium">{money(row.total, row.currency)}</span>
      ),
    },
    {
      key: 'status',
      header: t('Durum'),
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
      <PageHeader title={t('Faturalarım')} description={t('Tüm fatura ve ödeme geçmişiniz.')} />
      <Card>
        <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[14rem] flex-1">
            <label htmlFor="invoice-search" className="sr-only">
              {t('Fatura numarası ara')}</label>
            <Input
              id="invoice-search"
              type="search"
              placeholder={t('Fatura no ara…')}
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="invoice-status" className="sr-only">
              {t('Duruma göre filtrele')}</label>
            <Select
              id="invoice-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">{t('Tüm faturalar')}</option>
              <option value="unpaid">{t('Ödenmemiş')}</option>
              <option value="overdue">{t('Vadesi geçmiş')}</option>
              <option value="paid">{t('Ödenmiş')}</option>
              <option value="cancelled">{t('İptal')}</option>
              <option value="refunded">{t('İade')}</option>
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
          onRowClick={(row) => navigate(`/panel/invoices/${row.id}`)}
          empty={{ title: t('Fatura bulunamadı') }}
        />
      </Card>
    </>
  )
}
