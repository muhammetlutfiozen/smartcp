import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Wallet } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { Badge, Card, CardBody, LoadingBlock, Stat, Tabs } from '@/components/ui'
import { useList, useListState } from '@/hooks/useList'
import { fetchData } from '@/lib/api'
import { useAuth } from '@/hooks/useAuth'
import { date, money } from '@/lib/format'
import { t } from '@/i18n'

interface Transaction {
  id: number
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

interface Credit {
  id: number
  invoice_id: number
  date: string
  description: string
  amount: string
}

export default function ClientBilling() {
  const [tab, setTab] = useState('odemeler')
  const { client } = useAuth()

  return (
    <>
      <PageHeader
        title={t('Ödeme Geçmişi')}
        description={t('Yaptığınız ödemeler ve hesabınızdaki bakiye hareketleri.')}
      />

      <div className="mb-6 grid gap-4 sm:grid-cols-3">
        <Stat
          label={t('Kullanılabilir bakiye')}
          value={money(client?.credit ?? '0', client?.currency)}
          icon={<Wallet className="size-4" />}
        />
      </div>

      <Card>
        <Tabs
          tabs={[
            { id: 'odemeler', label: t('Ödemeler') },
            { id: 'bakiye', label: t('Bakiye hareketleri') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'odemeler' ? <TransactionList /> : <CreditList />}
      </Card>
    </>
  )
}

function TransactionList() {
  const state = useListState('-date')
  const { rows, meta, loading } = useList<Transaction>(
    'client-transactions',
    '/client/transactions',
    state,
  )

  const columns: Column<Transaction>[] = [
    {
      key: 'date',
      header: t('Tarih'),
      render: (row) => <span className="tabular text-sm">{date(row.date)}</span>,
    },
    {
      key: 'description',
      header: t('Açıklama'),
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate text-sm">{row.description || t('Ödeme')}</p>
          <p className="muted-text truncate font-mono text-xs">{row.transaction_id}</p>
        </div>
      ),
    },
    {
      key: 'gateway',
      header: t('Yöntem'),
      render: (row) => <span className="muted-text text-sm">{row.gateway}</span>,
    },
    {
      key: 'amount_in',
      header: t('Tutar'),
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm font-medium">
          {money(row.amount_in, row.currency)}
        </span>
      ),
    },
    {
      key: 'refunded',
      header: '',
      align: 'right',
      render: (row) => (row.refunded ? <Badge tone="info">{t('İade edildi')}</Badge> : null),
    },
  ]

  return (
    <DataTable
      columns={columns}
      rows={rows}
      loading={loading}
      meta={meta}
      onPageChange={state.setPage}
      rowKey={(row) => row.id}
      empty={{
        title: t('Ödeme kaydı yok'),
        description: t('Tamamlanan ödemeleriniz burada listelenir.'),
      }}
    />
  )
}

function CreditList() {
  const { data, isLoading } = useQuery({
    queryKey: ['client', 'credits'],
    queryFn: () => fetchData<Credit[]>('/client/credits'),
  })

  if (isLoading) return <LoadingBlock rows={4} />

  const rows = data ?? []
  if (rows.length === 0) {
    return (
      <CardBody>
        <p className="muted-text text-sm">{t('Bakiye hareketi yok.')}</p>
      </CardBody>
    )
  }

  return (
    <ul className="divide-y divide-[var(--border)]">
      {rows.map((credit) => {
        const amount = Number.parseFloat(credit.amount)
        return (
          <li key={credit.id} className="flex flex-wrap items-center gap-3 px-5 py-3">
            <div className="min-w-0 flex-1">
              <p className="text-sm font-medium">{credit.description || t('Bakiye hareketi')}</p>
              <p className="muted-text text-xs">{date(credit.date)}</p>
            </div>
            <span
              className={
                amount < 0
                  ? 'tabular text-sm font-medium text-[var(--danger)]'
                  : 'tabular text-sm font-medium text-[var(--success)]'
              }
            >
              {amount > 0 ? '+' : ''}
              {money(credit.amount)}
            </span>
          </li>
        )
      })}
    </ul>
  )
}
