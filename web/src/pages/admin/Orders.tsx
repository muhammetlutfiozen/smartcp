import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Check, X } from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Button, Card, Checkbox, Modal, Select, useToast } from '@/components/ui'
import { date, money } from '@/lib/format'
import { status } from '@/lib/status'
import { useAuth } from '@/hooks/useAuth'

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
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const state = useListState('-date')
  const [selected, setSelected] = useState<Order | null>(null)
  const [provision, setProvision] = useState(true)
  const { rows, meta, loading } = useList<Order>('admin-orders', '/admin/orders', state)

  const act = useMutation({
    mutationFn: (payload: { id: number; action: string }) =>
      api.post(`/admin/orders/${payload.id}/action`, {
        action: payload.action,
        provision,
        reason: 'Yönetici işlemi',
      }),
    onSuccess: () => {
      toast.success('Sipariş güncellendi')
      setSelected(null)
      void queryClient.invalidateQueries({ queryKey: ['admin-orders'] })
    },
    onError: (error) =>
      toast.error('İşlem başarısız', error instanceof ApiError ? error.message : ''),
  })

  const columns: Column<Order>[] = [
    {
      key: 'number',
      header: 'Sipariş',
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
      header: 'Tarih',
      sortable: true,
      render: (row) => <span className="tabular text-sm">{date(row.date)}</span>,
    },
    {
      key: 'payment_method',
      header: 'Ödeme',
      render: (row) => <span className="muted-text text-sm">{row.payment_method || '—'}</span>,
    },
    {
      key: 'fraud',
      header: 'Risk',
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
      header: 'Tutar',
      sortable: true,
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm font-medium">{money(row.amount, row.currency)}</span>
      ),
    },
    {
      key: 'status',
      header: 'Durum',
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
      <PageHeader title="Siparişler" description="Gelen tüm siparişler." />

      <Card>
        <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="w-48">
            <label htmlFor="order-status" className="sr-only">
              Duruma göre filtrele
            </label>
            <Select
              id="order-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">Tüm siparişler</option>
              <option value="pending">Bekleyenler</option>
              <option value="active">Aktif</option>
              <option value="fraud">Dolandırıcılık</option>
              <option value="cancelled">İptal</option>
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
          onRowClick={setSelected}
          empty={{ title: 'Sipariş bulunamadı' }}
        />
      </Card>

      <Modal
        open={!!selected}
        onClose={() => setSelected(null)}
        title={`Sipariş ${selected?.number ?? ''}`}
        description={selected ? `${date(selected.date)} · ${money(selected.amount, selected.currency)}` : undefined}
        footer={
          selected &&
          can('orders.manage') && (
            <>
              <Button
                variant="ghost"
                onClick={() => act.mutate({ id: selected.id, action: 'cancel' })}
                loading={act.isPending}
              >
                <X className="size-4" />
                İptal et
              </Button>
              <Button
                onClick={() => act.mutate({ id: selected.id, action: 'accept' })}
                loading={act.isPending}
                disabled={selected.status === 'active'}
              >
                <Check className="size-4" />
                Onayla ve kur
              </Button>
            </>
          )
        }
      >
        {selected && (
          <div className="space-y-4">
            <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
              {selected.items?.map((item) => (
                <li key={item.id} className="px-4 py-2.5 text-sm">
                  {item.description}
                </li>
              ))}
            </ul>

            {selected.invoice_id > 0 && (
              <Link
                to={`/admin/faturalar/${selected.invoice_id}`}
                className="inline-block text-sm text-[var(--primary)] hover:underline"
              >
                Faturayı görüntüle →
              </Link>
            )}

            {can('orders.manage') && selected.status !== 'active' && (
              <Checkbox
                label="Onaylarken hizmetleri otomatik kur"
                description="Kapalıysa hizmetler beklemede kalır ve elle kurulur."
                checked={provision}
                onChange={(event) => setProvision(event.target.checked)}
              />
            )}
          </div>
        )}
      </Modal>
    </>
  )
}
