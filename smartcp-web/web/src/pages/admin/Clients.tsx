import { useTabParam } from '@/hooks/useTabParam'
import { useNavigate } from 'react-router-dom'
import { Plus } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Button, Card, Input, Select, Tabs } from '@/components/ui'
import { date, money } from '@/lib/format'
import { status } from '@/lib/status'
import { useAuth } from '@/hooks/useAuth'
import { ClientGroupsPanel } from './Groups'
import { t } from '@/i18n'

interface Client {
  id: number
  client_number: string
  first_name: string
  last_name: string
  company_name: string
  email: string
  country: string
  status: string
  credit: string
  currency: string
  created_at: string
  group?: { name: string; colour: string }
}

export default function AdminClients() {
  const { can } = useAuth()
  const [tab, setTab] = useTabParam('clients')

  return (
    <>
      <PageHeader
        title={t('Müşteriler')}
        description={t('Tüm müşteri hesapları ve indirim grupları.')}
        actions={
          tab === 'clients' &&
          can('clients.create') && <NewClientButton />
        }
      />
      <Card>
        <Tabs
          tabs={[
            { id: 'clients', label: t('Müşteriler') },
            { id: 'groups', label: t('Müşteri grupları') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'clients' ? <ClientList /> : <ClientGroupsPanel />}
      </Card>
    </>
  )
}

function NewClientButton() {
  const navigate = useNavigate()
  return (
    <Button onClick={() => navigate('/admin/clients/new')}>
      <Plus className="size-4" />
      {t('Yeni müşteri')}</Button>
  )
}

function ClientList() {
  const navigate = useNavigate()
  const state = useListState('-id')
  const { rows, meta, loading } = useList<Client>('admin-clients', '/admin/clients', state)

  const columns: Column<Client>[] = [
    {
      key: 'last_name',
      header: t('Müşteri'),
      sortable: true,
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate font-medium">
            {row.company_name || `${row.first_name} ${row.last_name}`}
          </p>
          <p className="muted-text truncate text-xs">{row.email}</p>
        </div>
      ),
    },
    {
      key: 'client_number',
      header: t('No'),
      sortable: true,
      render: (row) => <span className="font-mono text-xs">{row.client_number}</span>,
    },
    {
      key: 'group',
      header: t('Grup'),
      render: (row) => (row.group ? <Badge tone="info">{row.group.name}</Badge> : <span className="muted-text">—</span>),
    },
    {
      key: 'credit',
      header: t('Bakiye'),
      sortable: true,
      align: 'right',
      render: (row) => (
        <span className={Number(row.credit) > 0 ? 'tabular text-sm text-[var(--success)]' : 'tabular text-sm'}>
          {money(row.credit, row.currency)}
        </span>
      ),
    },
    {
      key: 'created_at',
      header: t('Kayıt'),
      sortable: true,
      align: 'right',
      render: (row) => <span className="tabular text-sm">{date(row.created_at)}</span>,
    },
    {
      key: 'status',
      header: t('Durum'),
      sortable: true,
      align: 'right',
      render: (row) => {
        const info = status('client', row.status)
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
      <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[16rem] flex-1">
            <label htmlFor="client-search" className="sr-only">
              {t('Müşteri ara')}</label>
            <Input
              id="client-search"
              type="search"
              placeholder={t('Ad, e-posta, şirket veya müşteri no…')}
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="client-status" className="sr-only">
              {t('Duruma göre filtrele')}</label>
            <Select
              id="client-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">{t('Tüm durumlar')}</option>
              <option value="active">{t('Aktif')}</option>
              <option value="inactive">{t('Pasif')}</option>
              <option value="closed">{t('Kapalı')}</option>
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
          onRowClick={(row) => navigate(`/admin/clients/${row.id}`)}
          empty={{ title: t('Müşteri bulunamadı') }}
        />
    </>
  )
}
