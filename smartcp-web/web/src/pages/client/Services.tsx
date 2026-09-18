import { useNavigate } from 'react-router-dom'
import { Server } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Input, Select } from '@/components/ui'
import { date, money } from '@/lib/format'
import { cycleLabel, status } from '@/lib/status'
import { t } from '@/i18n'

interface Service {
  id: number
  domain: string
  status: string
  billing_cycle: string
  recurring_amount: string
  currency: string
  next_due_date: string
  product?: { name: string; group?: { name: string } }
}

export default function ClientServices() {
  const navigate = useNavigate()
  const state = useListState('-id')
  const { rows, meta, loading } = useList<Service>('client-services', '/client/services', state)

  const columns: Column<Service>[] = [
    {
      key: 'domain',
      header: t('Hizmet'),
      sortable: true,
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate font-medium">{row.domain || '—'}</p>
          <p className="muted-text truncate text-xs">{row.product?.name ?? t('Ürün silinmiş')}</p>
        </div>
      ),
    },
    {
      key: 'billing_cycle',
      header: t('Dönem'),
      render: (row) => <span className="text-sm">{cycleLabel(row.billing_cycle)}</span>,
    },
    {
      key: 'recurring',
      header: t('Tutar'),
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm">{money(row.recurring_amount, row.currency)}</span>
      ),
    },
    {
      key: 'next_due_date',
      header: t('Sonraki Ödeme'),
      sortable: true,
      align: 'right',
      render: (row) => <span className="tabular text-sm">{date(row.next_due_date)}</span>,
    },
    {
      key: 'status',
      header: t('Durum'),
      sortable: true,
      align: 'right',
      render: (row) => {
        const info = status('service', row.status)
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
      <PageHeader title={t('Hizmetlerim')} description={t('Satın aldığınız tüm hizmetler.')} />

      <Card>
        <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[14rem] flex-1">
            <label htmlFor="service-search" className="sr-only">
              {t('Alan adına göre ara')}</label>
            <Input
              id="service-search"
              type="search"
              placeholder={t('Alan adı ara…')}
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="service-status" className="sr-only">
              {t('Duruma göre filtrele')}</label>
            <Select
              id="service-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">{t('Tüm durumlar')}</option>
              <option value="active">{t('Aktif')}</option>
              <option value="pending">{t('Beklemede')}</option>
              <option value="suspended">{t('Askıda')}</option>
              <option value="terminated">{t('Sonlandırıldı')}</option>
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
          onRowClick={(row) => navigate(`/panel/services/${row.id}`)}
          empty={{
            title: t('Hizmet bulunamadı'),
            description: t('Filtreleri temizleyin veya mağazadan yeni bir paket alın.'),
          }}
        />
      </Card>
    </>
  )
}

export { Server }
