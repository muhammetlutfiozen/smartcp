import { useState } from 'react'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Input, Modal, Select, Tabs } from '@/components/ui'
import { dateTime } from '@/lib/format'
import { t } from '@/i18n'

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
  const [tab, setTab] = useTabParam('activity')

  return (
    <>
      <PageHeader title={t('Günlükler')} description={t('Sistem, modül ve e-posta kayıtları.')} />
      <Card>
        <Tabs
          tabs={[
            { id: 'activity', label: t('İşlem günlüğü') },
            { id: 'modules', label: t('Modül çağrıları') },
            { id: 'email', label: t('E-posta') },
            { id: 'logins', label: t('Girişler') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'activity' && <ActivityLog />}
        {tab === 'modules' && <ModuleLog />}
        {tab === 'email' && <EmailLog />}
        {tab === 'logins' && <LoginLog />}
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
      header: t('Zaman'),
      render: (row) => <span className="tabular text-sm">{dateTime(row.date)}</span>,
    },
    {
      key: 'actor',
      header: t('Kim'),
      render: (row) => <span className="text-sm">{row.actor || t('Sistem')}</span>,
    },
    {
      key: 'action',
      header: t('İşlem'),
      render: (row) => <code className="font-mono text-xs">{row.action}</code>,
    },
    {
      key: 'description',
      header: t('Açıklama'),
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
          {t('Günlükte ara')}</label>
        <Input
          id="log-search"
          type="search"
          placeholder={t('Açıklama, işlem veya kullanıcı…')}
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
        empty={{ title: t('Kayıt yok') }}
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
      header: t('Zaman'),
      render: (row) => <span className="tabular text-sm">{dateTime(row.date)}</span>,
    },
    {
      key: 'module',
      header: t('Modül'),
      render: (row) => <code className="font-mono text-xs">{row.module}</code>,
    },
    {
      key: 'action',
      header: t('İşlem'),
      render: (row) => <span className="text-sm">{row.action}</span>,
    },
    {
      key: 'duration',
      header: t('Süre'),
      align: 'right',
      render: (row) => <span className="tabular muted-text text-xs">{row.duration_ms} ms</span>,
    },
    {
      key: 'success',
      header: t('Sonuç'),
      align: 'right',
      render: (row) => (
        <Badge tone={row.success ? 'success' : 'danger'}>{row.success ? t('Başarılı') : t('Hata')}</Badge>
      ),
    },
  ]

  return (
    <>
      <div className="flex gap-3 border-b border-[var(--border)] p-4">
        <div className="w-48">
          <label htmlFor="modlog-failed" className="sr-only">
            {t('Sonuca göre filtrele')}</label>
          <Select
            id="modlog-failed"
            value={state.filters.failed ?? ''}
            onChange={(event) => state.setFilter('failed', event.target.value)}
          >
            <option value="">{t('Tüm çağrılar')}</option>
            <option value="true">{t('Sadece hatalar')}</option>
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
        empty={{ title: t('Modül çağrısı yok') }}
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
              <h3 className="data-label mb-1">{t('İstek')}</h3>
              <pre className="max-h-64 overflow-auto rounded-lg bg-[var(--muted)] p-3 font-mono text-xs whitespace-pre-wrap">
                {selected.request}
              </pre>
            </section>
            <section>
              <h3 className="data-label mb-1">{t('Yanıt')}</h3>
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
      header: t('Zaman'),
      render: (row) => <span className="tabular text-sm">{dateTime(row.date)}</span>,
    },
    {
      key: 'to',
      header: t('Alıcı'),
      render: (row) => <span className="text-sm">{row.to}</span>,
    },
    {
      key: 'subject',
      header: t('Konu'),
      render: (row) => <span className="text-sm">{row.subject}</span>,
    },
    {
      key: 'status',
      header: t('Durum'),
      align: 'right',
      render: (row) => (
        <Badge tone={row.status === 'sent' ? 'success' : 'danger'}>
          {row.status === 'sent' ? t('Gönderildi') : t('Hata')}
        </Badge>
      ),
    },
  ]

  return (
    <>
      <div className="border-b border-[var(--border)] p-4">
        <label htmlFor="email-search" className="sr-only">
          {t('E-posta ara')}</label>
        <Input
          id="email-search"
          type="search"
          placeholder={t('Konu veya alıcı…')}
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
        empty={{ title: t('E-posta kaydı yok') }}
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
          {t('E-posta içeriği müşteri kaydında saklanır; buradan yalnızca gönderim durumu izlenir.')}</p>
      </Modal>
    </>
  )
}

interface LoginRow {
  id: number
  date: string
  identity: string
  scope: string
  ip_address: string
  success: boolean
  reason: string
  user_agent: string
}

/** LoginLog lists sign-in attempts for both areas, which is where a locked
 *  account or a brute-force run is diagnosed. */
function LoginLog() {
  const state = useListState('-date')
  const { rows, meta, loading } = useList<LoginRow>('logs-logins', '/admin/logs/logins', state)

  const columns: Column<LoginRow>[] = [
    {
      key: 'date',
      header: t('Zaman'),
      render: (row) => <span className="tabular text-sm">{dateTime(row.date)}</span>,
    },
    {
      key: 'identity',
      header: t('Kimlik'),
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate text-sm">{row.identity}</p>
          <p className="muted-text truncate text-xs" title={row.user_agent}>{row.user_agent}</p>
        </div>
      ),
    },
    {
      key: 'scope',
      header: t('Alan'),
      render: (row) => <Badge tone={row.scope === 'admin' ? 'info' : 'neutral'}>{row.scope === 'admin' ? t('Personel') : t('Müşteri')}</Badge>,
    },
    {
      key: 'ip_address',
      header: 'IP',
      render: (row) => <span className="font-mono text-xs">{row.ip_address}</span>,
    },
    {
      key: 'success',
      header: t('Sonuç'),
      align: 'right',
      render: (row) => (
        <Badge tone={row.success ? 'success' : 'danger'}>{row.success ? t('Başarılı') : row.reason || t('Başarısız')}</Badge>
      ),
    },
  ]

  return (
    <>
      <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
        <div className="min-w-[16rem] flex-1">
          <label htmlFor="login-search" className="sr-only">
            {t('Giriş ara')}</label>
          <Input
            id="login-search"
            type="search"
            placeholder={t('E-posta veya IP…')}
            value={state.search}
            onChange={(event) => state.setSearch(event.target.value)}
          />
        </div>
        <div className="w-40">
          <Select value={state.filters.scope ?? ''} onChange={(event) => state.setFilter('scope', event.target.value)} aria-label={t('Alan')}>
            <option value="">{t('Tüm alanlar')}</option>
            <option value="client">{t('Müşteri')}</option>
            <option value="admin">{t('Personel')}</option>
          </Select>
        </div>
        <div className="w-40">
          <Select value={state.filters.success ?? ''} onChange={(event) => state.setFilter('success', event.target.value)} aria-label={t('Sonuç')}>
            <option value="">{t('Tüm sonuçlar')}</option>
            <option value="true">{t('Başarılı')}</option>
            <option value="false">{t('Başarısız')}</option>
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
        empty={{ title: t('Giriş kaydı yok') }}
        dense
      />
    </>
  )
}
