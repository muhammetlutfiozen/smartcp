import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Button, Card, Modal, Tabs, useToast } from '@/components/ui'
import { date, money, number } from '@/lib/format'
import { useAuth } from '@/hooks/useAuth'

interface Affiliate {
  id: number
  code: string
  visitors: number
  balance: string
  withdrawn: string
  active: boolean
  commission_rate: string
  client?: { first_name: string; last_name: string; company_name: string; email: string }
}

interface Withdrawal {
  id: number
  affiliate_id: number
  amount: string
  method: string
  status: string
  date: string
  details: Record<string, unknown>
}

export default function AdminAffiliates() {
  const [tab, setTab] = useTabParam('ortaklar')

  return (
    <>
      <PageHeader title="Ortaklık" description="Referans programı ve komisyon ödemeleri." />
      <Card>
        <Tabs
          tabs={[
            { id: 'ortaklar', label: 'Ortaklar' },
            { id: 'odemeler', label: 'Ödeme talepleri' },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'ortaklar' ? <AffiliateList /> : <WithdrawalList />}
      </Card>
    </>
  )
}

function AffiliateList() {
  const state = useListState('-balance')
  const { rows, meta, loading } = useList<Affiliate>('admin-affiliates', '/admin/affiliates', state)

  const columns: Column<Affiliate>[] = [
    {
      key: 'client',
      header: 'Ortak',
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate font-medium">
            {row.client?.company_name ||
              `${row.client?.first_name ?? ''} ${row.client?.last_name ?? ''}`.trim() ||
              '—'}
          </p>
          <p className="muted-text font-mono text-xs">{row.code}</p>
        </div>
      ),
    },
    {
      key: 'visitors',
      header: 'Ziyaretçi',
      sortable: true,
      align: 'right',
      render: (row) => <span className="tabular text-sm">{number(row.visitors)}</span>,
    },
    {
      key: 'commission_rate',
      header: 'Komisyon',
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm">%{Number(row.commission_rate).toFixed(0)}</span>
      ),
    },
    {
      key: 'balance',
      header: 'Bakiye',
      sortable: true,
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm font-medium">{money(row.balance)}</span>
      ),
    },
    {
      key: 'withdrawn',
      header: 'Ödenen',
      align: 'right',
      render: (row) => <span className="tabular muted-text text-sm">{money(row.withdrawn)}</span>,
    },
    {
      key: 'active',
      header: 'Durum',
      align: 'right',
      render: (row) => (
        <Badge tone={row.active ? 'success' : 'neutral'}>{row.active ? 'Aktif' : 'Pasif'}</Badge>
      ),
    },
  ]

  return (
    <DataTable
      columns={columns}
      rows={rows}
      loading={loading}
      meta={meta}
      onPageChange={state.setPage}
      sort={state.sort}
      onSortChange={state.setSort}
      rowKey={(row) => row.id}
      empty={{ title: 'Ortak yok' }}
    />
  )
}

function WithdrawalList() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const state = useListState('-date')
  const [selected, setSelected] = useState<Withdrawal | null>(null)
  const { rows, meta, loading } = useList<Withdrawal>('admin-withdrawals', '/admin/withdrawals', state)

  const process = useMutation({
    mutationFn: (payload: { id: number; status: string }) =>
      api.post(`/admin/withdrawals/${payload.id}`, { status: payload.status, notes: '' }),
    onSuccess: () => {
      toast.success('Talep işlendi')
      setSelected(null)
      void queryClient.invalidateQueries({ queryKey: ['admin-withdrawals'] })
    },
    onError: (error) =>
      toast.error('İşlenemedi', error instanceof ApiError ? error.message : ''),
  })

  const columns: Column<Withdrawal>[] = [
    {
      key: 'date',
      header: 'Tarih',
      sortable: true,
      render: (row) => <span className="tabular text-sm">{date(row.date)}</span>,
    },
    {
      key: 'amount',
      header: 'Tutar',
      align: 'right',
      render: (row) => <span className="tabular font-medium">{money(row.amount)}</span>,
    },
    {
      key: 'method',
      header: 'Yöntem',
      render: (row) => <span className="text-sm">{row.method}</span>,
    },
    {
      key: 'status',
      header: 'Durum',
      align: 'right',
      render: (row) => (
        <Badge
          tone={
            row.status === 'paid' ? 'success' : row.status === 'rejected' ? 'danger' : 'warning'
          }
        >
          {row.status === 'paid'
            ? 'Ödendi'
            : row.status === 'rejected'
              ? 'Reddedildi'
              : row.status === 'approved'
                ? 'Onaylandı'
                : 'Talep edildi'}
        </Badge>
      ),
    },
  ]

  return (
    <>
      <DataTable
        columns={columns}
        rows={rows}
        loading={loading}
        meta={meta}
        onPageChange={state.setPage}
        rowKey={(row) => row.id}
        onRowClick={can('affiliates.manage') ? setSelected : undefined}
        empty={{ title: 'Ödeme talebi yok' }}
      />

      <Modal
        open={!!selected}
        onClose={() => setSelected(null)}
        title="Ödeme talebi"
        description={selected ? `${money(selected.amount)} · ${selected.method}` : undefined}
        footer={
          selected && (
            <>
              <Button
                variant="ghost"
                onClick={() => process.mutate({ id: selected.id, status: 'rejected' })}
                loading={process.isPending}
              >
                Reddet
              </Button>
              <Button
                onClick={() => process.mutate({ id: selected.id, status: 'paid' })}
                loading={process.isPending}
              >
                Ödendi olarak işaretle
              </Button>
            </>
          )
        }
      >
        {selected && (
          <dl className="space-y-3 text-sm">
            <div className="flex justify-between">
              <dt className="muted-text">Tarih</dt>
              <dd>{date(selected.date)}</dd>
            </div>
            <div className="flex justify-between">
              <dt className="muted-text">Tutar</dt>
              <dd className="font-medium">{money(selected.amount)}</dd>
            </div>
            {Object.entries(selected.details ?? {}).map(([key, value]) => (
              <div key={key} className="flex justify-between gap-3">
                <dt className="muted-text">{key}</dt>
                <dd className="text-right font-mono break-all">{String(value)}</dd>
              </div>
            ))}
          </dl>
        )}
      </Modal>
    </>
  )
}
