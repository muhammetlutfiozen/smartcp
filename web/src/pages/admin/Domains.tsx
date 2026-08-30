import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { RefreshCw } from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Button, Card, Input, Modal, Select, useToast } from '@/components/ui'
import { date, daysUntil, money } from '@/lib/format'
import { status } from '@/lib/status'
import { useAuth } from '@/hooks/useAuth'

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
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const state = useListState('expiry_date')
  const [selected, setSelected] = useState<Domain | null>(null)
  const { rows, meta, loading } = useList<Domain>('admin-domains', '/admin/domains', state)

  const action = useMutation({
    mutationFn: (payload: { id: number; action: string; years?: number }) =>
      api.post(`/admin/domains/${payload.id}/action`, {
        action: payload.action,
        years: payload.years ?? 1,
      }),
    onSuccess: () => {
      toast.success('İşlem tamamlandı')
      setSelected(null)
      void queryClient.invalidateQueries({ queryKey: ['admin-domains'] })
    },
    onError: (error) =>
      toast.error('İşlem başarısız', error instanceof ApiError ? error.message : ''),
  })

  const columns: Column<Domain>[] = [
    {
      key: 'domain',
      header: 'Alan adı',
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
      header: 'Kayıt firması',
      render: (row) => <span className="text-sm">{row.registrar || '—'}</span>,
    },
    {
      key: 'expiry_date',
      header: 'Bitiş',
      sortable: true,
      render: (row) => {
        const remaining = daysUntil(row.expiry_date)
        return (
          <div>
            <p className="tabular text-sm">{date(row.expiry_date)}</p>
            {remaining !== null && remaining <= 45 && (
              <p className={remaining < 0 ? 'text-xs text-[var(--danger)]' : 'text-xs text-[var(--warning)]'}>
                {remaining < 0 ? `${Math.abs(remaining)} gün geçti` : `${remaining} gün`}
              </p>
            )}
          </div>
        )
      },
    },
    {
      key: 'recurring',
      header: 'Yenileme',
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm">{money(row.recurring_amount, row.currency)}</span>
      ),
    },
    {
      key: 'status',
      header: 'Durum',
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
      <PageHeader title="Alan Adları" description="Kayıtlı tüm alan adları." />

      <Card>
        <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[16rem] flex-1">
            <label htmlFor="dom-search" className="sr-only">
              Alan adı ara
            </label>
            <Input
              id="dom-search"
              type="search"
              placeholder="Alan adı ara…"
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="dom-status" className="sr-only">
              Duruma göre filtrele
            </label>
            <Select
              id="dom-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">Tüm durumlar</option>
              <option value="active">Aktif</option>
              <option value="pending">Beklemede</option>
              <option value="pending_transfer">Transfer</option>
              <option value="expired">Süresi doldu</option>
            </Select>
          </div>
          <div className="w-44">
            <label htmlFor="dom-expiring" className="sr-only">
              Süresi dolanları göster
            </label>
            <Select
              id="dom-expiring"
              value={state.filters.expiring_days ?? ''}
              onChange={(event) => state.setFilter('expiring_days', event.target.value)}
            >
              <option value="">Tüm tarihler</option>
              <option value="7">7 gün içinde</option>
              <option value="30">30 gün içinde</option>
              <option value="90">90 gün içinde</option>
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
          empty={{ title: 'Alan adı bulunamadı' }}
          dense
        />
      </Card>

      <Modal
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected?.domain ?? ''}
        description="Kayıt firması işlemleri"
        footer={
          <Button variant="ghost" onClick={() => setSelected(null)}>
            Kapat
          </Button>
        }
      >
        {selected && (
          <div className="space-y-4">
            <dl className="grid gap-3 sm:grid-cols-2">
              <Row label="Kayıt firması" value={selected.registrar || '—'} />
              <Row label="Durum" value={status('domain', selected.status).label} />
              <Row label="Kayıt tarihi" value={date(selected.reg_date)} />
              <Row label="Bitiş tarihi" value={date(selected.expiry_date)} />
              <Row label="Sonraki ödeme" value={date(selected.next_due_date)} />
              <Row label="Otomatik yenileme" value={selected.auto_renew ? 'Açık' : 'Kapalı'} />
            </dl>

            {can('domains.register') && (
              <div className="flex flex-wrap gap-2 border-t border-[var(--border)] pt-4">
                <Button
                  variant="outline"
                  size="sm"
                  loading={action.isPending}
                  onClick={() => action.mutate({ id: selected.id, action: 'sync' })}
                >
                  <RefreshCw className="size-4" />
                  Senkronize et
                </Button>
                {selected.status === 'pending' && (
                  <Button
                    size="sm"
                    loading={action.isPending}
                    onClick={() => action.mutate({ id: selected.id, action: 'register' })}
                  >
                    Kaydı tamamla
                  </Button>
                )}
                <Button
                  variant="outline"
                  size="sm"
                  loading={action.isPending}
                  onClick={() => action.mutate({ id: selected.id, action: 'renew', years: 1 })}
                >
                  1 yıl yenile
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  loading={action.isPending}
                  onClick={() => action.mutate({ id: selected.id, action: 'epp' })}
                >
                  EPP kodu al
                </Button>
              </div>
            )}
          </div>
        )}
      </Modal>
    </>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="data-label">{label}</dt>
      <dd className="mt-0.5 text-sm">{value}</dd>
    </div>
  )
}
