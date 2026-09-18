import { useState } from 'react'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Input, Modal, Select, Tabs } from '@/components/ui'
import { dateTime } from '@/lib/format'

interface ActivityRow {
  id: number
  date: string
  action: string
  entity: string
  entity_id: number
  description: string
  actor: string
  ip_address: string
}

interface ModuleRow {
  id: number
  date: string
  module: string
  action: string
  request: string
  response: string
  success: boolean
  duration_ms: number
}

interface EmailRow {
  id: number
  date: string
  subject: string
  to: string
  status: string
  error: string
}

export default function AdminLogs() {
  const [tab, setTab] = useTabParam('islem')

  return (
    <>
      <PageHeader title="Günlükler" description="Sistem, modül ve e-posta kayıtları." />
      <Card>
        <Tabs
          tabs={[
            { id: 'islem', label: 'İşlem günlüğü' },
            { id: 'modul', label: 'Modül çağrıları' },
            { id: 'email', label: 'E-posta' },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'islem' && <ActivityLog />}
        {tab === 'modul' && <ModuleLog />}
        {tab === 'email' && <EmailLog />}
      </Card>
    </>
  )
}

function ActivityLog() {
  const state = useListState('-date')
  const { rows, meta, loading } = useList<ActivityRow>('logs-activity', '/admin/logs/activity', state)

  const columns: Column<ActivityRow>[] = [
    {
      key: 'date',
      header: 'Zaman',
      render: (row) => <span className="tabular text-sm">{dateTime(row.date)}</span>,
    },
    {
      key: 'actor',
      header: 'Kim',
      render: (row) => <span className="text-sm">{row.actor || 'Sistem'}</span>,
    },
    {
      key: 'action',
      header: 'İşlem',
      render: (row) => <code className="font-mono text-xs">{row.action}</code>,
    },
    {
      key: 'description',
      header: 'Açıklama',
      render: (row) => <span className="text-sm">{row.description}</span>,
    },
    {
      key: 'ip',
      header: 'IP',
      align: 'right',
      render: (row) => <span className="muted-text font-mono text-xs">{row.ip_address}</span>,
    },
  ]

  return (
    <>
      <div className="border-b border-[var(--border)] p-4">
        <label htmlFor="log-search" className="sr-only">
          Günlükte ara
        </label>
        <Input
          id="log-search"
          type="search"
          placeholder="Açıklama, işlem veya kullanıcı…"
          value={state.search}
          onChange={(event) => state.setSearch(event.target.value)}
        />
      </div>
      <DataTable
        columns={columns}
        rows={rows}
        loading={loading}
        meta={meta}
        onPageChange={state.setPage}
        rowKey={(row) => row.id}
        empty={{ title: 'Kayıt yok' }}
        dense
      />
    </>
  )
}

function ModuleLog() {
  const state = useListState('-date')
  const [selected, setSelected] = useState<ModuleRow | null>(null)
  const { rows, meta, loading } = useList<ModuleRow>('logs-modules', '/admin/logs/modules', state)

  const columns: Column<ModuleRow>[] = [
    {
      key: 'date',
      header: 'Zaman',
      render: (row) => <span className="tabular text-sm">{dateTime(row.date)}</span>,
    },
    {
      key: 'module',
      header: 'Modül',
      render: (row) => <code className="font-mono text-xs">{row.module}</code>,
    },
    {
      key: 'action',
      header: 'İşlem',
      render: (row) => <span className="text-sm">{row.action}</span>,
    },
    {
      key: 'duration',
      header: 'Süre',
      align: 'right',
      render: (row) => <span className="tabular muted-text text-xs">{row.duration_ms} ms</span>,
    },
    {
      key: 'success',
      header: 'Sonuç',
      align: 'right',
      render: (row) => (
        <Badge tone={row.success ? 'success' : 'danger'}>{row.success ? 'Başarılı' : 'Hata'}</Badge>
      ),
    },
  ]

  return (
    <>
      <div className="flex gap-3 border-b border-[var(--border)] p-4">
        <div className="w-48">
          <label htmlFor="modlog-failed" className="sr-only">
            Sonuca göre filtrele
          </label>
          <Select
            id="modlog-failed"
            value={state.filters.failed ?? ''}
            onChange={(event) => state.setFilter('failed', event.target.value)}
          >
            <option value="">Tüm çağrılar</option>
            <option value="true">Sadece hatalar</option>
          </Select>
        </div>
      </div>
      <DataTable
        columns={columns}
        rows={rows}
        loading={loading}
        meta={meta}
        onPageChange={state.setPage}
        rowKey={(row) => row.id}
        onRowClick={setSelected}
        empty={{ title: 'Modül çağrısı yok' }}
        dense
      />

      <Modal
        open={!!selected}
        onClose={() => setSelected(null)}
        title={`${selected?.module ?? ''} · ${selected?.action ?? ''}`}
        description={selected ? dateTime(selected.date) : undefined}
        size="xl"
      >
        {selected && (
          <div className="space-y-4">
            <section>
              <h3 className="data-label mb-1">İstek</h3>
              <pre className="max-h-64 overflow-auto rounded-lg bg-[var(--muted)] p-3 font-mono text-xs whitespace-pre-wrap">
                {selected.request}
              </pre>
            </section>
            <section>
              <h3 className="data-label mb-1">Yanıt</h3>
              <pre className="max-h-80 overflow-auto rounded-lg bg-[var(--muted)] p-3 font-mono text-xs whitespace-pre-wrap">
                {selected.response}
              </pre>
            </section>
          </div>
        )}
      </Modal>
    </>
  )
}

function EmailLog() {
  const state = useListState('-date')
  const [selected, setSelected] = useState<EmailRow | null>(null)
  const { rows, meta, loading } = useList<EmailRow>('logs-emails', '/admin/logs/emails', state)

  const columns: Column<EmailRow>[] = [
    {
      key: 'date',
      header: 'Zaman',
      render: (row) => <span className="tabular text-sm">{dateTime(row.date)}</span>,
    },
    {
      key: 'to',
      header: 'Alıcı',
      render: (row) => <span className="text-sm">{row.to}</span>,
    },
    {
      key: 'subject',
      header: 'Konu',
      render: (row) => <span className="text-sm">{row.subject}</span>,
    },
    {
      key: 'status',
      header: 'Durum',
      align: 'right',
      render: (row) => (
        <Badge tone={row.status === 'sent' ? 'success' : 'danger'}>
          {row.status === 'sent' ? 'Gönderildi' : 'Hata'}
        </Badge>
      ),
    },
  ]

  return (
    <>
      <div className="border-b border-[var(--border)] p-4">
        <label htmlFor="email-search" className="sr-only">
          E-posta ara
        </label>
        <Input
          id="email-search"
          type="search"
          placeholder="Konu veya alıcı…"
          value={state.search}
          onChange={(event) => state.setSearch(event.target.value)}
        />
      </div>
      <DataTable
        columns={columns}
        rows={rows}
        loading={loading}
        meta={meta}
        onPageChange={state.setPage}
        rowKey={(row) => row.id}
        onRowClick={setSelected}
        empty={{ title: 'E-posta kaydı yok' }}
        dense
      />

      <Modal
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected?.subject ?? ''}
        description={selected ? `${selected.to} · ${dateTime(selected.date)}` : undefined}
        size="lg"
      >
        {selected?.error && (
          <p className="mb-3 rounded-lg bg-[var(--danger-bg)] p-3 text-sm text-[var(--danger)]">
            {selected.error}
          </p>
        )}
        <p className="muted-text text-sm">
          E-posta içeriği müşteri kaydında saklanır; buradan yalnızca gönderim durumu izlenir.
        </p>
      </Modal>
    </>
  )
}
