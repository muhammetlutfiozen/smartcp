import { useTabParam } from '@/hooks/useTabParam'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Play, X } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { ApiError, api, fetchData } from '@/lib/api'
import { Badge, Button, Card, Input, Modal, Select, Tabs, useToast } from '@/components/ui'
import { date, dateTime, money } from '@/lib/format'
import { cycleLabel, status } from '@/lib/status'

interface Service {
  id: number
  domain: string
  username: string
  status: string
  billing_cycle: string
  recurring_amount: string
  currency: string
  next_due_date: string
  client?: { first_name: string; last_name: string; company_name: string }
  product?: { name: string }
  server?: { name: string }
}

export default function AdminServices() {
  const [tab, setTab] = useTabParam('services')
  const queue = useQuery({
    queryKey: ['admin', 'module-queue'],
    queryFn: () => fetchData<QueueEntry[]>('/admin/module-queue', { per_page: 100 }),
  })
  const cancellations = useQuery({
    queryKey: ['admin', 'cancellations'],
    queryFn: () => fetchData<Cancellation[]>('/admin/cancellations', { per_page: 100 }),
  })

  const pendingCancellations = (cancellations.data ?? []).filter(
    (row) => row.status === 'pending',
  ).length
  const openQueue = (queue.data ?? []).filter((row) => !row.completed).length

  return (
    <>
      <PageHeader
        title="Hizmetler"
        description="Sağlanan hizmetler, iptal talepleri ve bekleyen modül işleri."
      />
      <Card>
        <Tabs
          tabs={[
            { id: 'services', label: 'Hizmetler' },
            { id: 'cancellations', label: 'İptal talepleri', badge: pendingCancellations },
            { id: 'queue', label: 'Modül kuyruğu', badge: openQueue },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'services' && <ServiceList />}
        {tab === 'cancellations' && <CancellationList />}
        {tab === 'queue' && <ModuleQueueList />}
      </Card>
    </>
  )
}

function ServiceList() {
  const navigate = useNavigate()
  const state = useListState('-id')
  const { rows, meta, loading } = useList<Service>('admin-services', '/admin/services', state)

  const columns: Column<Service>[] = [
    {
      key: 'domain',
      header: 'Hizmet',
      sortable: true,
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate font-medium">{row.domain || '—'}</p>
          <p className="muted-text truncate text-xs">{row.product?.name}</p>
        </div>
      ),
    },
    {
      key: 'client',
      header: 'Müşteri',
      render: (row) => (
        <span className="text-sm">
          {row.client?.company_name || `${row.client?.first_name ?? ''} ${row.client?.last_name ?? ''}`}
        </span>
      ),
    },
    {
      key: 'server',
      header: 'Sunucu',
      render: (row) => <span className="muted-text text-sm">{row.server?.name ?? '—'}</span>,
    },
    {
      key: 'billing',
      header: 'Dönem',
      render: (row) => <span className="text-sm">{cycleLabel(row.billing_cycle)}</span>,
    },
    {
      key: 'recurring',
      header: 'Tutar',
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm">{money(row.recurring_amount, row.currency)}</span>
      ),
    },
    {
      key: 'next_due_date',
      header: 'Sonraki ödeme',
      sortable: true,
      align: 'right',
      render: (row) => <span className="tabular text-sm">{date(row.next_due_date)}</span>,
    },
    {
      key: 'status',
      header: 'Durum',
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
      <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[16rem] flex-1">
            <label htmlFor="svc-search" className="sr-only">
              Hizmet ara
            </label>
            <Input
              id="svc-search"
              type="search"
              placeholder="Alan adı veya kullanıcı adı…"
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="svc-status" className="sr-only">
              Duruma göre filtrele
            </label>
            <Select
              id="svc-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">Tüm durumlar</option>
              <option value="pending">Beklemede</option>
              <option value="active">Aktif</option>
              <option value="suspended">Askıda</option>
              <option value="terminated">Sonlandırıldı</option>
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
          onRowClick={(row) => navigate(`/admin/services/${row.id}`)}
          empty={{ title: 'Hizmet bulunamadı' }}
          dense
        />
    </>
  )
}

interface Cancellation {
  id: number
  client_id: number
  service_id: number
  reason: string
  type: string
  status: string
  handled_at: string | null
  created_at: string
}

const CANCEL_TYPES: Record<string, string> = {
  immediate: 'Hemen',
  end_of_billing: 'Dönem sonunda',
}

/** CancellationList works the queue of customer cancellation requests. */
function CancellationList() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [confirm, setConfirm] = useState<{ row: Cancellation; action: string } | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'cancellations'],
    queryFn: () => fetchData<Cancellation[]>('/admin/cancellations', { per_page: 100 }),
  })

  const process = useMutation({
    mutationFn: ({ id, action }: { id: number; action: string }) =>
      api.post(`/admin/cancellations/${id}`, { action }),
    onSuccess: () => {
      toast.success('İptal talebi işlendi')
      void queryClient.invalidateQueries({ queryKey: ['admin', 'cancellations'] })
      void queryClient.invalidateQueries({ queryKey: ['admin-services'] })
      setConfirm(null)
    },
    onError: (error) =>
      toast.error('İşlenemedi', error instanceof ApiError ? error.message : ''),
  })

  const columns: Column<Cancellation>[] = [
    {
      key: 'service_id',
      header: 'Hizmet',
      render: (row) => (
        <Link
          to={`/admin/services/${row.service_id}`}
          className="font-mono text-sm hover:underline"
          onClick={(event) => event.stopPropagation()}
        >
          #{row.service_id}
        </Link>
      ),
    },
    { key: 'reason', header: 'Gerekçe', render: (row) => row.reason || '—' },
    {
      key: 'type',
      header: 'Zamanlama',
      render: (row) => (
        <span className="muted-text text-sm">{CANCEL_TYPES[row.type] ?? row.type}</span>
      ),
    },
    {
      key: 'created_at',
      header: 'Talep',
      render: (row) => <span className="tabular text-sm">{date(row.created_at)}</span>,
    },
    {
      key: 'status',
      header: 'Durum',
      align: 'right',
      render: (row) => {
        const info = status('service', row.status === 'pending' ? 'pending' : row.status)
        return <Badge tone={info.tone}>{info.label}</Badge>
      },
    },
    {
      key: 'actions',
      header: '',
      align: 'right',
      render: (row) =>
        row.status !== 'pending' ? null : (
          <div className="flex justify-end gap-1">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setConfirm({ row, action: 'complete' })}
              aria-label="İptali onayla ve hizmeti sonlandır"
            >
              <Check className="size-4" />
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setConfirm({ row, action: 'reject' })}
              aria-label="İptal talebini reddet"
            >
              <X className="size-4" />
            </Button>
          </div>
        ),
    },
  ]

  return (
    <>
      <DataTable
        columns={columns}
        rows={data ?? []}
        loading={isLoading}
        rowKey={(row) => row.id}
        empty={{
          title: 'Bekleyen iptal talebi yok',
          description: 'Müşteri iptal istediğinde talep burada belirir.',
        }}
        dense
      />

      <Modal
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title={confirm?.action === 'complete' ? 'İptali tamamla' : 'Talebi reddet'}
        description={
          confirm?.action === 'complete'
            ? 'Hizmet sunucudan sonlandırılacak. Bu işlem geri alınamaz.'
            : 'Talep reddedilecek, hizmet çalışmaya devam edecek.'
        }
        footer={
          confirm && (
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setConfirm(null)}>
                Vazgeç
              </Button>
              <Button
                variant={confirm.action === 'complete' ? 'danger' : 'primary'}
                loading={process.isPending}
                onClick={() => process.mutate({ id: confirm.row.id, action: confirm.action })}
              >
                {confirm.action === 'complete' ? 'Sonlandır' : 'Reddet'}
              </Button>
            </div>
          )
        }
      >
        <p className="text-sm">{confirm?.row.reason || 'Gerekçe belirtilmemiş.'}</p>
      </Modal>
    </>
  )
}

interface QueueEntry {
  id: number
  service_id: number
  service_type: string
  module: string
  action: string
  attempts: number
  last_attempt: string | null
  next_attempt: string | null
  last_error: string
  completed: boolean
}

/** ModuleQueueList shows provisioning calls that failed and are being retried
 *  with exponential backoff, and lets staff force a run now. */
function ModuleQueueList() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [detail, setDetail] = useState<QueueEntry | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'module-queue'],
    queryFn: () => fetchData<QueueEntry[]>('/admin/module-queue', { per_page: 100 }),
  })

  const run = useMutation({
    mutationFn: () => api.post<{ processed: number }>('/admin/module-queue/run'),
    onSuccess: ({ data: result }) => {
      toast.success('Kuyruk çalıştırıldı', `${result.processed} iş işlendi.`)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'module-queue'] })
    },
    onError: (error) =>
      toast.error('Kuyruk çalıştırılamadı', error instanceof ApiError ? error.message : ''),
  })

  const columns: Column<QueueEntry>[] = [
    {
      key: 'module',
      header: 'Modül / işlem',
      render: (row) => (
        <div className="min-w-0">
          <p className="font-medium">{row.module}</p>
          <p className="muted-text text-xs">{row.action}</p>
        </div>
      ),
    },
    {
      key: 'service_id',
      header: 'Kayıt',
      render: (row) => (
        <span className="muted-text font-mono text-sm">
          {row.service_type} #{row.service_id}
        </span>
      ),
    },
    {
      key: 'attempts',
      header: 'Deneme',
      align: 'right',
      render: (row) => <span className="tabular text-sm">{row.attempts}</span>,
    },
    {
      key: 'next_attempt',
      header: 'Sonraki deneme',
      render: (row) => (
        <span className="tabular text-sm">{dateTime(row.next_attempt)}</span>
      ),
    },
    {
      key: 'completed',
      header: 'Durum',
      align: 'right',
      render: (row) =>
        row.completed ? (
          <Badge tone="success">Tamamlandı</Badge>
        ) : (
          <Badge tone="warning">Bekliyor</Badge>
        ),
    },
  ]

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border)] p-4">
        <p className="muted-text text-sm">
          Başarısız sağlama çağrıları üstel geri çekilmeyle yeniden denenir.
        </p>
        <Button size="sm" variant="secondary" loading={run.isPending} onClick={() => run.mutate()}>
          <Play className="size-4" /> Şimdi çalıştır
        </Button>
      </div>

      <DataTable
        columns={columns}
        rows={data ?? []}
        loading={isLoading}
        rowKey={(row) => row.id}
        onRowClick={setDetail}
        empty={{
          title: 'Kuyruk boş',
          description: 'Bekleyen veya başarısız modül işi yok.',
        }}
        dense
      />

      <Modal
        open={!!detail}
        onClose={() => setDetail(null)}
        title={detail ? `${detail.module} · ${detail.action}` : ''}
        size="lg"
      >
        {detail && (
          <div className="space-y-3 text-sm">
            <p>
              <span className="muted-text">Son deneme:</span> {dateTime(detail.last_attempt)}
            </p>
            <p>
              <span className="muted-text">Sonraki deneme:</span> {dateTime(detail.next_attempt)}
            </p>
            <div>
              <p className="data-label mb-1">Son hata</p>
              <pre className="overflow-x-auto rounded-lg bg-[var(--muted)] p-3 text-xs">
                {detail.last_error || 'Hata kaydı yok'}
              </pre>
            </div>
          </div>
        )}
      </Modal>
    </>
  )
}
