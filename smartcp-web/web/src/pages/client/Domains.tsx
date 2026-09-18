import { useNavigate } from 'react-router-dom'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Input, Select } from '@/components/ui'
import { date, daysUntil, money } from '@/lib/format'
import { status } from '@/lib/status'
import { t } from '@/i18n'

interface Domain {
  id: number
  domain: string
  status: string
  registrar: string
  expiry_date: string
  next_due_date: string
  recurring_amount: string
  currency: string
  auto_renew: boolean
}

export default function ClientDomains() {
  const navigate = useNavigate()
  const state = useListState('expiry_date')
  const { rows, meta, loading } = useList<Domain>('client-domains', '/client/domains', state)

  const columns: Column<Domain>[] = [
    {
      key: 'domain',
      header: t('Alan adı'),
      sortable: true,
      render: (row) => <span className="font-medium">{row.domain}</span>,
    },
    {
      key: 'expiry_date',
      header: t('Bitiş tarihi'),
      sortable: true,
      render: (row) => {
        const remaining = daysUntil(row.expiry_date)
        return (
          <div>
            <p className="tabular text-sm">{date(row.expiry_date)}</p>
            {remaining !== null && remaining <= 60 && (
              <p
                className={
                  remaining < 0
                    ? 'text-xs text-[var(--danger)]'
                    : 'text-xs text-[var(--warning)]'
                }
              >
                {remaining < 0 ? t('{0} gün geçti', { 0: Math.abs(remaining) }) : t('{0} gün kaldı', { 0: remaining })}
              </p>
            )}
          </div>
        )
      },
    },
    {
      key: 'auto_renew',
      header: t('Otomatik yenileme'),
      align: 'center',
      render: (row) => (
        <Badge tone={row.auto_renew ? 'success' : 'neutral'}>
          {row.auto_renew ? t('Açık') : t('Kapalı')}
        </Badge>
      ),
    },
    {
      key: 'recurring',
      header: t('Yenileme ücreti'),
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm">{money(row.recurring_amount, row.currency)}</span>
      ),
    },
    {
      key: 'status',
      header: t('Durum'),
      align: 'right',
      render: (row) => {
        const info = status('domain', row.status)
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
      <PageHeader title={t('Alan Adlarım')} description={t('Kayıtlı tüm alan adlarınız.')} />
      <Card>
        <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[14rem] flex-1">
            <label htmlFor="domain-search" className="sr-only">
              {t('Alan adı ara')}</label>
            <Input
              id="domain-search"
              type="search"
              placeholder={t('Alan adı ara…')}
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="domain-status" className="sr-only">
              {t('Duruma göre filtrele')}</label>
            <Select
              id="domain-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">{t('Tüm durumlar')}</option>
              <option value="active">{t('Aktif')}</option>
              <option value="pending">{t('Beklemede')}</option>
              <option value="pending_transfer">{t('Transfer sürüyor')}</option>
              <option value="expired">{t('Süresi doldu')}</option>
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
          onRowClick={(row) => navigate(`/panel/domains/${row.id}`)}
          empty={{ title: t('Alan adı bulunamadı') }}
        />
      </Card>
    </>
  )
}
