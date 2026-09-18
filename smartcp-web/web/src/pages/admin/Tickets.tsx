import { useTabParam } from '@/hooks/useTabParam'
import { useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { fetchData } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Input, Select, Tabs } from '@/components/ui'
import { DepartmentsPanel, EscalationPanel, RepliesPanel } from './SupportSetup'
import { relative } from '@/lib/format'
import { status } from '@/lib/status'
import { t } from '@/i18n'

interface Ticket {
  id: number
  number: string
  subject: string
  status: string
  priority: string
  last_reply: string
  last_replier: string
  department?: { name: string }
  client?: { first_name: string; last_name: string; company_name: string }
  assignee?: { first_name: string; last_name: string }
}

export default function AdminTickets() {
  const [tab, setTab] = useTabParam('tickets')

  return (
    <>
      <PageHeader
        title={t('Destek')}
        description={t('Talep kuyruğu, departmanlar, hazır yanıtlar ve yükseltme kuralları.')}
      />
      <Card>
        <Tabs
          tabs={[
            { id: 'tickets', label: t('Talepler') },
            { id: 'departments', label: t('Departmanlar') },
            { id: 'replies', label: t('Hazır yanıtlar') },
            { id: 'escalations', label: t('Yükseltme kuralları') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'tickets' && <TicketList />}
        {tab === 'departments' && <DepartmentsPanel />}
        {tab === 'replies' && <RepliesPanel />}
        {tab === 'escalations' && <EscalationPanel />}
      </Card>
    </>
  )
}

function TicketList() {
  const navigate = useNavigate()
  const state = useListState('-last_reply')
  const { rows, meta, loading } = useList<Ticket>('admin-tickets', '/admin/tickets', state)

  const { data: departments } = useQuery({
    queryKey: ['admin', 'ticket-departments'],
    queryFn: () => fetchData<{ id: number; name: string }[]>('/admin/ticket-departments'),
  })

  const columns: Column<Ticket>[] = [
    {
      key: 'subject',
      header: t('Konu'),
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate font-medium">{row.subject}</p>
          <p className="muted-text truncate text-xs">
            {row.number} ·{' '}
            {row.client?.company_name ||
              `${row.client?.first_name ?? ''} ${row.client?.last_name ?? ''}`.trim() ||
              t('Misafir')}
          </p>
        </div>
      ),
    },
    {
      key: 'department',
      header: t('Departman'),
      render: (row) => <span className="text-sm">{row.department?.name ?? '—'}</span>,
    },
    {
      key: 'assignee',
      header: t('Atanan'),
      render: (row) => (
        <span className="muted-text text-sm">
          {row.assignee ? `${row.assignee.first_name} ${row.assignee.last_name}` : t('Atanmamış')}
        </span>
      ),
    },
    {
      key: 'priority',
      header: t('Öncelik'),
      sortable: true,
      render: (row) => {
        const info = status('priority', row.priority)
        return <Badge tone={info.tone}>{info.label}</Badge>
      },
    },
    {
      key: 'last_reply',
      header: t('Son yanıt'),
      sortable: true,
      align: 'right',
      render: (row) => (
        <div className="text-right">
          <p className="muted-text text-sm">{relative(row.last_reply)}</p>
          <p className="muted-text text-xs">
            {row.last_replier === 'client' ? t('Müşteri') : t('Personel')}
          </p>
        </div>
      ),
    },
    {
      key: 'status',
      header: t('Durum'),
      sortable: true,
      align: 'right',
      render: (row) => {
        const info = status('ticket', row.status)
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
          <div className="min-w-[14rem] flex-1">
            <label htmlFor="tkt-search" className="sr-only">
              {t('Talep ara')}</label>
            <Input
              id="tkt-search"
              type="search"
              placeholder={t('Konu, numara veya içerik…')}
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="tkt-status" className="sr-only">
              {t('Duruma göre filtrele')}</label>
            <Select
              id="tkt-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">{t('Tüm talepler')}</option>
              <option value="active">{t('Sadece aktif (kapalı olmayan)')}</option>
              <option value="open">{t('Açık')}</option>
              <option value="customer_reply">{t('Müşteri yanıtı')}</option>
              <option value="answered">{t('Yanıtlandı')}</option>
              <option value="in_progress">{t('İşlemde')}</option>
              <option value="closed">{t('Kapalı')}</option>
            </Select>
          </div>
          <div className="w-48">
            <label htmlFor="tkt-dept" className="sr-only">
              {t('Departmana göre filtrele')}</label>
            <Select
              id="tkt-dept"
              value={state.filters.department_id ?? ''}
              onChange={(event) => state.setFilter('department_id', event.target.value)}
            >
              <option value="">{t('Tüm departmanlar')}</option>
              {departments?.map((department) => (
                <option key={department.id} value={department.id}>
                  {department.name}
                </option>
              ))}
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
          onRowClick={(row) => navigate(`/admin/tickets/${row.id}`)}
          empty={{ title: t('Destek talebi bulunamadı') }}
          dense
        />
    </>
  )
}
