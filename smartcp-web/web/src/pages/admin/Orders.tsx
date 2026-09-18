import { useNavigate } from 'react-router-dom'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Select } from '@/components/ui'
import { date, money } from '@/lib/format'
import { status } from '@/lib/status'
import { t } from '@/i18n'

interface Order {
  id: number
  number: string
  status: string
  date: string
  amount: string
  currency: string
  payment_method: string
  fraud_score: number
  invoice_id: number
  client?: { id: number; first_name: string; last_name: string; company_name: string }
  items?: { id: number; description: string; type: string }[]
}

export default function AdminOrders() {
  const navigate = useNavigate()
  const state = useListState('-date')
  const { rows, meta, loading } = useList<Order>('admin-orders', '/admin/orders', state)


  const columns: Column<Order>[] = [
    {
      key: 'number',
      header: t('Sipariş'),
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
      key: 'date',
      header: t('Tarih'),
      sortable: true,
      render: (row) => <span className="tabular text-sm">{date(row.date)}</span>,
    },
    {
      key: 'payment_method',
      header: t('Ödeme'),
      render: (row) => <span className="muted-text text-sm">{row.payment_method || '—'}</span>,
    },
    {
      key: 'fraud',
      header: t('Risk'),
      align: 'center',
      render: (row) =>
        row.fraud_score > 0 ? (
          <Badge tone={row.fraud_score > 50 ? 'danger' : 'warning'}>
            {row.fraud_score.toFixed(0)}
          </Badge>
        ) : (
          <span className="muted-text">—</span>
        ),
    },
    {
      key: 'amount',
      header: t('Tutar'),
      sortable: true,
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm font-medium">{money(row.amount, row.currency)}</span>
      ),
    },
    {
      key: 'status',
      header: t('Durum'),
      sortable: true,
      align: 'right',
      render: (row) => {
        const info = status('order', row.status)
        return (
          <Badge tone={info.tone} dot>
            {info.label}
          </Badge>
        )
      },
    },
  ]

  return (
    <>
      <PageHeader title={t('Siparişler')} description={t('Gelen tüm siparişler.')} />

      <Card>
        <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="w-48">
            <label htmlFor="order-status" className="sr-only">
              {t('Duruma göre filtrele')}</label>
            <Select
              id="order-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">{t('Tüm siparişler')}</option>
              <option value="pending">{t('Bekleyenler')}</option>
              <option value="active">{t('Aktif')}</option>
              <option value="fraud">{t('Dolandırıcılık')}</option>
              <option value="cancelled">{t('İptal')}</option>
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
          onRowClick={(row) => navigate(`/admin/orders/${row.id}`)}
          empty={{ title: t('Sipariş bulunamadı') }}
        />
      </Card>

    </>
  )
}
