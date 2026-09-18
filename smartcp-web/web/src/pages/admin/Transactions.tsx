import { Link } from 'react-router-dom'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Input } from '@/components/ui'
import { dateTime, money } from '@/lib/format'
import { t } from '@/i18n'

interface Transaction {
  id: number
  client_id: number
  invoice_id: number
  gateway: string
  transaction_id: string
  date: string
  description: string
  amount_in: string
  amount_out: string
  fees: string
  currency: string
  refunded: boolean
}

export default function AdminTransactions() {
  const state = useListState('-date')
  const { rows, meta, loading } = useList<Transaction>(
    'admin-transactions',
    '/admin/transactions',
    state,
  )

  const columns: Column<Transaction>[] = [
    {
      key: 'date',
      header: t('Tarih'),
      sortable: true,
      render: (row) => <span className="tabular text-sm">{dateTime(row.date)}</span>,
    },
    {
      key: 'gateway',
      header: t('Yöntem'),
      render: (row) => <span className="text-sm">{row.gateway || '—'}</span>,
    },
    {
      key: 'transaction_id',
      header: t('Referans'),
      render: (row) => (
        <span className="muted-text font-mono text-xs">{row.transaction_id || '—'}</span>
      ),
    },
    {
      key: 'invoice',
      header: t('Fatura'),
      render: (row) =>
        row.invoice_id > 0 ? (
          <Link
            to={`/admin/invoices/${row.invoice_id}`}
            className="text-sm text-[var(--primary)] hover:underline"
            onClick={(event) => event.stopPropagation()}
          >
            #{row.invoice_id}
          </Link>
        ) : (
          <span className="muted-text">—</span>
        ),
    },
    {
      key: 'fees',
      header: t('Komisyon'),
      align: 'right',
      render: (row) => <span className="tabular muted-text text-sm">{money(row.fees, row.currency)}</span>,
    },
    {
      key: 'amount',
      header: t('Tutar'),
      sortable: true,
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm font-medium">{money(row.amount_in, row.currency)}</span>
      ),
    },
    {
      key: 'refunded',
      header: '',
      align: 'right',
      render: (row) => (row.refunded ? <Badge tone="info">{t('İade')}</Badge> : null),
    },
  ]

  return (
    <>
      <PageHeader title={t('Ödeme İşlemleri')} description={t('Tüm tahsilat ve iade hareketleri.')} />
      <Card>
        <div className="border-b border-[var(--border)] p-4">
          <label htmlFor="txn-search" className="sr-only">
            {t('İşlem ara')}</label>
          <Input
            id="txn-search"
            type="search"
            placeholder={t('Referans veya açıklama…')}
            value={state.search}
            onChange={(event) => state.setSearch(event.target.value)}
          />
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
          empty={{ title: t('İşlem yok') }}
          dense
        />
      </Card>
    </>
  )
}
