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
  reg_date: string
  expiry_date: string
  next_due_date: string
  recurring_amount: string
  currency: string
  auto_renew: boolean
  client?: { first_name: string; last_name: string; company_name: string }
}

export default function AdminDomains() {
  const navigate = useNavigate()
  const state = useListState('expiry_date')
  const { rows, meta, loading } = useList<Domain>('admin-domains', '/admin/domains', state)


  const columns: Column<Domain>[] = [
    {
      key: 'domain',
      header: t('Alan adı'),
      sortable: true,
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate font-medium">{row.domain}</p>
          <p className="muted-text truncate text-xs">
            {row.client?.company_name || `${row.client?.first_name ?? ''} ${row.client?.last_name ?? ''}`}
          </p>
        </div>
      ),
    },
    {
      key: 'registrar',
      header: t('Kayıt firması'),
      render: (row) => <span className="text-sm">{row.registrar || '—'}</span>,
    },
    {
      key: 'expiry_date',
      header: t('Bitiş'),
      sortable: true,
      render: (row) => {
        const remaining = daysUntil(row.expiry_date)
        return (
          <div>
            <p className="tabular text-sm">{date(row.expiry_date)}</p>
            {remaining !== null && remaining <= 45 && (
              <p className={remaining < 0 ? 'text-xs text-[var(--danger)]' : 'text-xs text-[var(--warning)]'}>
                {remaining < 0 ? t('{0} gün geçti', { 0: Math.abs(remaining) }) : t('{0} gün', { 0: remaining })}
              </p>
            )}
          </div>
        )
      },
    },
    {
      key: 'recurring',
      header: t('Yenileme'),
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm">{money(row.recurring_amount, row.currency)}</span>
      ),
    },
    {
      key: 'status',
      header: t('Durum'),
      sortable: true,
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
      <PageHeader title={t('Alan Adları')} description={t('Kayıtlı tüm alan adları.')} />

      <Card>
        <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[16rem] flex-1">
            <label htmlFor="dom-search" className="sr-only">
              {t('Alan adı ara')}</label>
            <Input
              id="dom-search"
              type="search"
              placeholder={t('Alan adı ara…')}
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="dom-status" className="sr-only">
              {t('Duruma göre filtrele')}</label>
            <Select
              id="dom-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">{t('Tüm durumlar')}</option>
              <option value="active">{t('Aktif')}</option>
              <option value="pending">{t('Beklemede')}</option>
              <option value="pending_transfer">{t('Transfer')}</option>
              <option value="expired">{t('Süresi doldu')}</option>
            </Select>
          </div>
          <div className="w-44">
            <label htmlFor="dom-expiring" className="sr-only">
              {t('Süresi dolanları göster')}</label>
            <Select
              id="dom-expiring"
              value={state.filters.expiring_days ?? ''}
              onChange={(event) => state.setFilter('expiring_days', event.target.value)}
            >
              <option value="">{t('Tüm tarihler')}</option>
              <option value="7">{t('7 gün içinde')}</option>
              <option value="30">{t('30 gün içinde')}</option>
              <option value="90">{t('90 gün içinde')}</option>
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
          onRowClick={(row) => navigate(`/admin/domains/${row.id}`)}
          empty={{ title: t('Alan adı bulunamadı') }}
          dense
        />
      </Card>

    </>
  )
}
