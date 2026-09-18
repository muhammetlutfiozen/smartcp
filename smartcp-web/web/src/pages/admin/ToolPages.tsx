import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, Database, Download, Link2, Plus, RefreshCw, Search, Trash2, Trash } from 'lucide-react'
import { api, fetchData, ApiError, tokens } from '@/lib/api'
import { dateTime, number } from '@/lib/format'
import { t } from '@/i18n'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Button, Card, CardBody, CardHeader, Checkbox, Field, Input, LoadingBlock, Modal, useToast } from '@/components/ui'

/* --------------------------------------------------------- WHOIS */

export function WhoisTool() {
  const [domain, setDomain] = useState('')
  const [record, setRecord] = useState('')
  const lookup = useMutation({
    mutationFn: async () => (await api.get<{ record: string }>('/admin/tools/whois', { domain })).data.record,
    onSuccess: setRecord,
    onError: (error) => setRecord(error instanceof ApiError ? error.message : t('Sorgu başarısız')),
  })
  return (
    <>
      <PageHeader title={t('WHOIS Sorgulama')} description={t('Alan adının kayıt bilgilerini doğrudan kayıt otoritesinden sorgular.')} />
      <Card><CardBody className="space-y-4">
        <form className="flex gap-2" onSubmit={(event) => { event.preventDefault(); lookup.mutate() }}>
          <Input placeholder="ornek.com" value={domain} onChange={(event) => setDomain(event.target.value)} className="max-w-sm" />
          <Button type="submit" loading={lookup.isPending}><Search className="size-4" /> {t('Sorgula')}</Button>
        </form>
        {record && <pre className="max-h-[32rem] overflow-auto rounded-lg bg-[var(--surface-2)] p-4 text-xs">{record}</pre>}
      </CardBody></Card>
    </>
  )
}

/* --------------------------------------------------------- DNS */

interface DNSResult { host: string; a: string[]; a_error?: string; mx: string[]; ns: string[]; txt: string[]; cname?: string }

export function DNSResolverTool() {
  const [host, setHost] = useState('')
  const [result, setResult] = useState<DNSResult | null>(null)
  const [error, setError] = useState('')
  const lookup = useMutation({
    mutationFn: async () => (await api.get<DNSResult>('/admin/tools/dns', { host })).data,
    onSuccess: (data) => { setResult(data); setError('') },
    onError: (err) => { setResult(null); setError(err instanceof ApiError ? err.message : t('Sorgu başarısız')) },
  })
  const block = (label: string, items: string[]) => (
    <div><h4 className="data-label mb-1">{label}</h4>{items.length === 0 ? <p className="muted-text text-sm">—</p> : <ul className="space-y-0.5 font-mono text-sm">{items.map((item) => <li key={item}>{item}</li>)}</ul>}</div>
  )
  return (
    <>
      <PageHeader title={t('Alan Adı Çözücü')} description={t('Bir alan adının A, CNAME, MX, NS ve TXT kayıtlarını çözer — "sitem açılmıyor" dendiğinde ilk bakılacak yer.')} />
      <Card><CardBody className="space-y-4">
        <form className="flex gap-2" onSubmit={(event) => { event.preventDefault(); lookup.mutate() }}>
          <Input placeholder="ornek.com" value={host} onChange={(event) => setHost(event.target.value)} className="max-w-sm" />
          <Button type="submit" loading={lookup.isPending}><Search className="size-4" /> {t('Çöz')}</Button>
        </form>
        {error && <p className="text-sm text-[var(--danger)]">{error}</p>}
        {result && (
          <div className="grid gap-4 sm:grid-cols-2">
            {block(t('A / AAAA'), result.a)}
            {result.cname ? block('CNAME', [result.cname]) : null}
            {block('MX', result.mx)}
            {block('NS', result.ns)}
            <div className="sm:col-span-2">{block('TXT', result.txt)}</div>
          </div>
        )}
      </CardBody></Card>
    </>
  )
}

/* ------------------------------------------------- Link tracking */

interface TrackedLink { id: number; name: string; slug: string; target_url: string; clicks: number; last_click: string | null; active: boolean }

export function LinkTrackingTool() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const state = useListState('-clicks')
  const { rows, meta, loading } = useList<TrackedLink>('admin-links', '/admin/tracked-links', state)
  const [editing, setEditing] = useState<Partial<TrackedLink> | null>(null)
  const base = window.location.origin + '/go/'

  const refresh = () => void queryClient.invalidateQueries({ queryKey: ['admin-links'] })
  const save = useMutation({
    mutationFn: (link: Partial<TrackedLink>) => api.post('/admin/tracked-links', link),
    onSuccess: () => { toast.success(t('Bağlantı kaydedildi')); setEditing(null); refresh() },
    onError: (error) => toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })
  const remove = useMutation({ mutationFn: (id: number) => api.delete(`/admin/tracked-links/${id}`), onSuccess: refresh })

  const columns: Column<TrackedLink>[] = [
    { key: 'name', header: t('Ad'), sortable: true, render: (row) => <div><p className="font-medium">{row.name}</p><p className="muted-text truncate text-xs">{row.target_url}</p></div> },
    { key: 'slug', header: t('Kısa bağlantı'), render: (row) => (
      <button type="button" className="inline-flex items-center gap-1 font-mono text-xs text-[var(--primary)]" onClick={() => { void navigator.clipboard?.writeText(base + row.slug); toast.success(t('Kopyalandı')) }}>
        {base + row.slug} <Copy className="size-3" />
      </button>
    ) },
    { key: 'clicks', header: t('Tıklama'), sortable: true, align: 'right', render: (row) => <span className="tabular">{row.clicks}</span> },
    { key: 'last_click', header: t('Son tıklama'), sortable: true, render: (row) => <span className="text-sm">{row.last_click ? dateTime(row.last_click) : '—'}</span> },
    { key: 'active', header: '', render: (row) => <Badge tone={row.active ? 'success' : 'neutral'}>{row.active ? t('Etkin') : t('Kapalı')}</Badge> },
    { key: 'actions', header: '', align: 'right', render: (row) => <div className="flex justify-end gap-1"><Button variant="ghost" size="sm" onClick={() => setEditing(row)}>{t('Düzenle')}</Button><Button variant="ghost" size="sm" aria-label={t('Sil')} onClick={() => remove.mutate(row.id)}><Trash2 className="size-4" /></Button></div> },
  ]

  return (
    <>
      <PageHeader title={t('Link İzleme')} description={t('Kampanya ve ortak bağlantıları için tıklama sayan kısa yönlendirmeler.')}
        actions={<Button onClick={() => setEditing({ active: true })}><Plus className="size-4" /> {t('Bağlantı ekle')}</Button>} />
      <Card><DataTable columns={columns} rows={rows} loading={loading} meta={meta} onPageChange={state.setPage} sort={state.sort} onSortChange={state.setSort} rowKey={(row) => row.id} empty={{ title: t('Bağlantı yok') }} dense /></Card>
      {editing && (
        <Modal open onClose={() => setEditing(null)} title={editing.id ? t('Bağlantıyı düzenle') : t('Yeni bağlantı')}
          footer={<><Button variant="outline" onClick={() => setEditing(null)}>{t('Vazgeç')}</Button><Button loading={save.isPending} onClick={() => save.mutate(editing)}>{t('Kaydet')}</Button></>}>
          <div className="space-y-3">
            <Field label={t('Ad')} required><Input value={editing.name ?? ''} onChange={(event) => setEditing({ ...editing, name: event.target.value })} /></Field>
            <Field label={t('Kısa ad')} hint={base + (editing.slug || '…')}><Input value={editing.slug ?? ''} onChange={(event) => setEditing({ ...editing, slug: event.target.value })} placeholder="yaz-kampanyasi" /></Field>
            <Field label={t('Hedef adres')} required><Input value={editing.target_url ?? ''} onChange={(event) => setEditing({ ...editing, target_url: event.target.value })} placeholder="https://…" /></Field>
            <Checkbox label={t('Etkin')} checked={editing.active ?? true} onChange={(event) => setEditing({ ...editing, active: event.target.checked })} />
          </div>
        </Modal>
      )}
    </>
  )
}

/* ------------------------------------------------ Integration code */

export function IntegrationCodeTool() {
  const toast = useToast()
  const origin = window.location.origin
  const snippets = [
    { title: t('Alan adı arama formu'), code: `<form action="${origin}/panel/store" method="get">\n  <input type="text" name="domain" placeholder="alanadiniz.com">\n  <button type="submit">Ara</button>\n</form>` },
    { title: t('Ürün sipariş bağlantısı'), code: `<a href="${origin}/panel/store/product/URUN_ID">Hemen sipariş ver</a>` },
    { title: t('Müşteri girişi bağlantısı'), code: t('<a href="{0}/login">Müşteri paneli</a>', { 0: origin }) },
    { title: t('Destek talebi bağlantısı'), code: `<a href="${origin}/panel/tickets">Destek talebi aç</a>` },
    { title: t('Lisans doğrulama (sunucu tarafı)'), code: `curl -X POST ${origin}/api/v1/license/check \\\n  -H 'Content-Type: application/json' \\\n  -d '{"key":"SCP-XXXX-XXXX-XXXX","domain":"musteri.com"}'` },
  ]
  return (
    <>
      <PageHeader title={t('Entegrasyon Kodu')} description={t('Kendi web sitenize yerleştirebileceğiniz hazır kod parçaları.')} />
      <div className="grid gap-4 lg:grid-cols-2">
        {snippets.map((snippet) => (
          <Card key={snippet.title}><CardHeader title={snippet.title} action={<Button variant="ghost" size="sm" onClick={() => { void navigator.clipboard?.writeText(snippet.code); toast.success(t('Kopyalandı')) }}><Copy className="size-4" /></Button>} />
            <CardBody><pre className="overflow-auto rounded-lg bg-[var(--surface-2)] p-3 text-xs">{snippet.code}</pre></CardBody></Card>
        ))}
      </div>
    </>
  )
}

/* ------------------------------------------------- Database status */

interface DBStatus { driver: string; tables: { name: string; rows: number }[]; table_count: number; rows: number; size_bytes?: number; path?: string }

function bytes(value?: number) {
  if (!value) return '—'
  if (value > 1 << 30) return `${(value / (1 << 30)).toFixed(2)} GB`
  if (value > 1 << 20) return `${(value / (1 << 20)).toFixed(1)} MB`
  return `${(value / 1024).toFixed(0)} KB`
}

export function DatabaseTool() {
  const { data, isLoading } = useQuery({ queryKey: ['admin', 'db-status'], queryFn: () => fetchData<DBStatus>('/admin/tools/database') })
  return (
    <>
      <PageHeader title={t('Veritabanı Durumu')} description={t('Tablolar ve satır sayıları.')} />
      {isLoading || !data ? <LoadingBlock rows={6} /> : (
        <div className="space-y-6">
          <div className="grid gap-4 sm:grid-cols-3">
            <Card><CardBody><p className="data-label">{t('Sürücü')}</p><p className="text-lg font-semibold">{data.driver}</p></CardBody></Card>
            <Card><CardBody><p className="data-label">{t('Tablo / satır')}</p><p className="text-lg font-semibold">{data.table_count} / {number(data.rows)}</p></CardBody></Card>
            <Card><CardBody><p className="data-label">{t('Boyut')}</p><p className="text-lg font-semibold">{bytes(data.size_bytes)}</p>{data.path && <p className="muted-text truncate text-xs">{data.path}</p>}</CardBody></Card>
          </div>
          <Card><CardBody className="p-0"><div className="overflow-x-auto"><table className="w-full text-sm">
            <thead><tr className="border-b border-[var(--border)] text-left"><th className="data-label px-4 py-2">{t('Tablo')}</th><th className="data-label px-4 py-2 text-right">{t('Satır')}</th></tr></thead>
            <tbody>{data.tables.map((table) => <tr key={table.name} className="border-b border-[var(--border)] last:border-0"><td className="px-4 py-1.5 font-mono text-xs">{table.name}</td><td className="tabular px-4 py-1.5 text-right">{number(table.rows)}</td></tr>)}</tbody>
          </table></div></CardBody></Card>
        </div>
      )}
    </>
  )
}

/* -------------------------------------------------------- Cleanup */

const CLEANUP_LABELS: Record<string, string> = {
  activity_log: t('İşlem günlüğü'), sessions: t('Süresi dolmuş oturumlar'), carts: t('Terk edilmiş sepetler'),
  module_queue: t('Tamamlanmış kuyruk kayıtları'), email_log: t('E-posta günlüğü'), gateway_log: t('Gateway günlüğü'),
  login_attempts: t('Giriş denemeleri'), notifications: t('Okunmuş bildirimler'),
}

export function CleanupTool() {
  const toast = useToast()
  const [result, setResult] = useState<Record<string, number> | null>(null)
  const run = useMutation({
    mutationFn: async () => (await api.post<Record<string, number>>('/admin/tools/cleanup')).data,
    onSuccess: (data) => { setResult(data); toast.success(t('Temizlik tamamlandı')) },
    onError: (error) => toast.error(t('Temizlik başarısız'), error instanceof ApiError ? error.message : ''),
  })
  return (
    <>
      <PageHeader title={t('Sistem Temizleme')} description={t('Eski günlükleri, süresi dolmuş oturumları ve terk edilmiş sepetleri siler. Haftalık otomasyon görevi de aynı işi yapar.')} />
      <Card><CardBody className="space-y-4">
        <ul className="muted-text list-inside list-disc text-sm">
          <li>{t('180 günden eski işlem günlüğü')}</li><li>{t('3 aydan eski e-posta ve gateway günlükleri')}</li>
          <li>{t('1 aydan eski giriş denemeleri ve okunmuş bildirimler')}</li><li>{t('Süresi dolmuş oturumlar, sepetler ve tamamlanmış kuyruk kayıtları')}</li>
        </ul>
        <Button loading={run.isPending} onClick={() => run.mutate()}><Trash className="size-4" /> {t('Şimdi temizle')}</Button>
        {result && (
          <table className="w-full max-w-md text-sm"><tbody>{Object.entries(result).map(([key, count]) => (
            <tr key={key} className="border-b border-[var(--border)] last:border-0"><td className="py-1.5">{t(CLEANUP_LABELS[key] ?? key)}</td><td className="tabular py-1.5 text-right">{number(count)}</td></tr>
          ))}</tbody></table>
        )}
      </CardBody></Card>
    </>
  )
}

/* ---------------------------------------------------- System info */

interface SystemInfo {
  version: string; environment: string; go_version: string; os: string; hostname: string; started_at: string; uptime_sec: number
  database: string; mail_driver: string; timezone: string; goroutines: number; memory_mb: number; modules: number
  last_cron_run: string; last_cron: string; app_url: string; client_url: string
}

function uptime(seconds: number) {
  const d = Math.floor(seconds / 86400), h = Math.floor((seconds % 86400) / 3600), m = Math.floor((seconds % 3600) / 60)
  return [d ? `${d}g` : '', h ? `${h}s` : '', `${m}dk`].filter(Boolean).join(' ')
}

export function SystemInfoTool() {
  const { data, isLoading } = useQuery({ queryKey: ['admin', 'system-info'], queryFn: () => fetchData<SystemInfo>('/admin/tools/system-info'), refetchInterval: 30_000 })
  if (isLoading || !data) return <LoadingBlock rows={8} />
  const rows: [string, string][] = [
    [t('Sürüm'), data.version], [t('Ortam'), data.environment], [t('Go sürümü'), data.go_version], [t('İşletim sistemi'), data.os],
    [t('Sunucu adı'), data.hostname], [t('Çalışma süresi'), uptime(data.uptime_sec)], [t('Başlangıç'), dateTime(data.started_at)],
    [t('Veritabanı'), data.database], [t('E-posta sürücüsü'), data.mail_driver], [t('Saat dilimi'), data.timezone],
    [t('Bellek'), `${data.memory_mb} MB`], [t('Goroutine'), String(data.goroutines)], [t('Derlenmiş modül'), String(data.modules)],
    [t('Son otomasyon'), data.last_cron ? `${data.last_cron} · ${dateTime(data.last_cron_run)}` : '—'],
    [t('Uygulama adresi'), data.app_url], [t('Müşteri adresi'), data.client_url],
  ]
  return (
    <>
      <PageHeader title={t('Sistem Bilgisi')} description={t('Panelin çalıştığı ortam — destek isterken ilk sorulanlar.')} />
      <Card><CardBody className="p-0"><table className="w-full text-sm"><tbody>{rows.map(([label, value]) => (
        <tr key={label} className="border-b border-[var(--border)] last:border-0"><td className="muted-text w-48 px-4 py-2">{label}</td><td className="px-4 py-2 font-mono text-xs">{value}</td></tr>
      ))}</tbody></table></CardBody></Card>
    </>
  )
}

/* -------------------------------------------------- System update */

export function SystemUpdateTool() {
  const { data } = useQuery({ queryKey: ['admin', 'system-info'], queryFn: () => fetchData<SystemInfo>('/admin/tools/system-info') })
  return (
    <>
      <PageHeader title={t('Sistem Güncelleme')} description={t('Smart CP tek bir ikili dosya olarak dağıtılır; güncelleme dosyayı değiştirip servisi yeniden başlatmaktan ibarettir.')} />
      <Card><CardBody className="space-y-4">
        <div className="flex items-center gap-3"><RefreshCw className="size-5 text-[var(--primary)]" /><div><p className="data-label">{t('Kurulu sürüm')}</p><p className="text-lg font-semibold">{data?.version ?? '…'}</p></div></div>
        <ol className="muted-text list-inside list-decimal space-y-1 text-sm">
          <li>{t('Ayarlar → Veritabanı Yedekleme ile yedek alın.')}</li>
          <li>{t('Yeni sürümün ikili dosyasını sunucuya kopyalayın ve mevcut smartcpd dosyasıyla değiştirin.')}</li>
          <li>{t('Servisi yeniden başlatın; şema güncellemesi açılışta otomatik uygulanır.')}</li>
          <li>{t('Bu sayfadaki sürüm numarasının değiştiğini doğrulayın.')}</li>
        </ol>
      </CardBody></Card>
    </>
  )
}

/* ---------------------------------------------------------- Backup */

export function BackupPanel() {
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  const download = async () => {
    setBusy(true)
    try {
      const response = await fetch('/api/v1/admin/tools/backup', { headers: { Authorization: `Bearer ${tokens.access ?? ''}` } })
      if (!response.ok) { const body = await response.json().catch(() => null); throw new Error(body?.error?.message ?? t('Yedek alınamadı')) }
      const blob = await response.blob()
      const name = response.headers.get('Content-Disposition')?.match(/filename="?([^";]+)"?/)?.[1] ?? 'smartcp-backup'
      const url = URL.createObjectURL(blob); const a = document.createElement('a'); a.href = url; a.download = name; a.click(); URL.revokeObjectURL(url)
    } catch (error) { toast.error(t('Yedek alınamadı'), error instanceof Error ? error.message : '') } finally { setBusy(false) }
  }
  return (
    <CardBody className="space-y-4">
      <div className="flex items-start gap-3"><Database className="mt-0.5 size-5 text-[var(--primary)]" /><div>
        <h3 className="font-semibold">{t('Veritabanı yedeği')}</h3>
        <p className="muted-text text-sm">{t('SQLite için tutarlı bir kopya (VACUUM INTO) üretilir; MySQL ve PostgreSQL için sunucudaki mysqldump / pg_dump kullanılır. İndirilen dosyayı panelin dışında bir yerde saklayın.')}</p>
      </div></div>
      <Button loading={busy} onClick={download}><Download className="size-4" /> {t('Yedeği indir')}</Button>
      <p className="muted-text text-xs"><Link2 className="mr-1 inline size-3" />{t('Yüklenen dosyalar (storage/uploads) bu yedeğe dahil değildir; onları ayrıca kopyalayın.')}</p>
    </CardBody>
  )
}

/* ---------------------------------------------- Simple list panels */

interface ListEntry { id: number; kind: string; value: string; label: string; notes: string; active: boolean; sort_order: number }

/** ListPanel edits one of the simple administrative lists. */
export function ListPanel({ kind, title, description, valueLabel, placeholder }: { kind: string; title: string; description: string; valueLabel: string; placeholder: string }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { data, isLoading } = useQuery({ queryKey: ['admin', 'lists', kind], queryFn: () => fetchData<ListEntry[]>(`/admin/lists/${kind}`) })
  const [draft, setDraft] = useState({ value: '', notes: '' })
  const refresh = () => void queryClient.invalidateQueries({ queryKey: ['admin', 'lists', kind] })
  const save = useMutation({
    mutationFn: (entry: Partial<ListEntry>) => api.post(`/admin/lists/${kind}`, entry),
    onSuccess: () => { setDraft({ value: '', notes: '' }); refresh() },
    onError: (error) => toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })
  const remove = useMutation({ mutationFn: (id: number) => api.delete(`/admin/lists/${kind}/${id}`), onSuccess: refresh })
  return (
    <CardBody className="space-y-4">
      <div><h3 className="font-semibold">{title}</h3><p className="muted-text text-sm">{description}</p></div>
      <form className="flex flex-wrap items-end gap-2" onSubmit={(event) => { event.preventDefault(); if (draft.value.trim()) save.mutate({ ...draft, active: true }) }}>
        <Field label={valueLabel} className="min-w-64 flex-1"><Input value={draft.value} onChange={(event) => setDraft({ ...draft, value: event.target.value })} placeholder={placeholder} /></Field>
        <Field label={t('Not')} className="min-w-48 flex-1"><Input value={draft.notes} onChange={(event) => setDraft({ ...draft, notes: event.target.value })} /></Field>
        <Button type="submit" loading={save.isPending}><Plus className="size-4" /> {t('Ekle')}</Button>
      </form>
      {isLoading ? <LoadingBlock rows={3} /> : (data ?? []).length === 0 ? <p className="muted-text text-sm">{t('Liste boş.')}</p> : (
        <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
          {(data ?? []).map((entry) => (
            <li key={entry.id} className="flex items-center gap-3 px-3 py-2 text-sm">
              <Checkbox checked={entry.active} onChange={(event) => save.mutate({ ...entry, active: event.target.checked })} label="" />
              <span className={`flex-1 ${entry.active ? '' : 'muted-text line-through'}`}>{entry.value}{entry.notes && <span className="muted-text ml-2 text-xs">— {entry.notes}</span>}</span>
              <Button variant="ghost" size="sm" aria-label={t('Sil')} onClick={() => remove.mutate(entry.id)}><Trash2 className="size-4" /></Button>
            </li>
          ))}
        </ul>
      )}
    </CardBody>
  )
}

/* ------------------------------------------------------- IP bans */

interface IPBan { id: number; ip_address: string; reason: string; expires_at: string | null }

export function IPBanPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const state = useListState('-id')
  const { rows, loading } = useList<IPBan>('admin-ip-bans', '/admin/ip-bans', state, 100)
  const [draft, setDraft] = useState({ ip_address: '', reason: '', expires_at: '' })
  const refresh = () => void queryClient.invalidateQueries({ queryKey: ['admin-ip-bans'] })
  const save = useMutation({
    mutationFn: () => api.post('/admin/ip-bans', { ...draft, expires_at: draft.expires_at ? new Date(draft.expires_at).toISOString() : null }),
    onSuccess: () => { setDraft({ ip_address: '', reason: '', expires_at: '' }); refresh() },
    onError: (error) => toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })
  const remove = useMutation({ mutationFn: (id: number) => api.delete(`/admin/ip-bans/${id}`), onSuccess: refresh })
  return (
    <CardBody className="space-y-4">
      <div><h3 className="font-semibold">{t('Yasaklı IP Adresleri')}</h3><p className="muted-text text-sm">{t('Listedeki adreslerden gelen istekler tamamen reddedilir. Boş bırakılan bitiş tarihi kalıcı yasak demektir.')}</p></div>
      <form className="flex flex-wrap items-end gap-2" onSubmit={(event) => { event.preventDefault(); if (draft.ip_address.trim()) save.mutate() }}>
        <Field label={t('IP adresi')}><Input value={draft.ip_address} onChange={(event) => setDraft({ ...draft, ip_address: event.target.value })} placeholder="203.0.113.10" /></Field>
        <Field label={t('Sebep')} className="min-w-48 flex-1"><Input value={draft.reason} onChange={(event) => setDraft({ ...draft, reason: event.target.value })} /></Field>
        <Field label={t('Bitiş')}><Input type="date" value={draft.expires_at} onChange={(event) => setDraft({ ...draft, expires_at: event.target.value })} /></Field>
        <Button type="submit" loading={save.isPending}><Plus className="size-4" /> {t('Yasakla')}</Button>
      </form>
      {loading ? <LoadingBlock rows={3} /> : rows.length === 0 ? <p className="muted-text text-sm">{t('Yasaklı adres yok.')}</p> : (
        <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
          {rows.map((ban) => (
            <li key={ban.id} className="flex items-center gap-3 px-3 py-2 text-sm">
              <span className="font-mono">{ban.ip_address}</span><span className="muted-text flex-1 text-xs">{ban.reason}</span>
              <span className="muted-text text-xs">{ban.expires_at ? dateTime(ban.expires_at) : t('Kalıcı')}</span>
              <Button variant="ghost" size="sm" aria-label={t('Kaldır')} onClick={() => remove.mutate(ban.id)}><Trash2 className="size-4" /></Button>
            </li>
          ))}
        </ul>
      )}
    </CardBody>
  )
}

/* -------------------------------------------------- Order statuses */

interface OrderStatusDef { id: number; title: string; colour: string; show_pending: boolean; show_active: boolean; show_cancelled: boolean; sort_order: number }

export function OrderStatusPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const state = useListState('sort_order')
  const { rows, loading } = useList<OrderStatusDef>('admin-order-statuses', '/admin/order-statuses', state, 100)
  const [editing, setEditing] = useState<Partial<OrderStatusDef> | null>(null)
  const refresh = () => void queryClient.invalidateQueries({ queryKey: ['admin-order-statuses'] })
  const save = useMutation({
    mutationFn: (row: Partial<OrderStatusDef>) => api.post('/admin/order-statuses', row),
    onSuccess: () => { setEditing(null); refresh() },
    onError: (error) => toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })
  const remove = useMutation({ mutationFn: (id: number) => api.delete(`/admin/order-statuses/${id}`), onSuccess: refresh })
  return (
    <CardBody className="space-y-4">
      <div className="flex items-start justify-between gap-3"><div><h3 className="font-semibold">{t('Sipariş Durumları')}</h3><p className="muted-text text-sm">{t('Sipariş listesinde kullanılan özel durum etiketleri ve hangi sekmede görünecekleri.')}</p></div>
        <Button size="sm" onClick={() => setEditing({ colour: '#2563EB', show_pending: true })}><Plus className="size-4" /> {t('Durum ekle')}</Button></div>
      {loading ? <LoadingBlock rows={3} /> : rows.length === 0 ? <p className="muted-text text-sm">{t('Sistem durumları (Beklemede, Aktif, Dolandırıcılık, İptal) her zaman kullanılabilir; burada ek etiketler tanımlayabilirsiniz.')}</p> : (
        <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
          {rows.map((row) => (
            <li key={row.id} className="flex items-center gap-3 px-3 py-2 text-sm">
              <span className="size-3 rounded-full" style={{ background: row.colour }} /><span className="flex-1 font-medium">{row.title}</span>
              <span className="muted-text text-xs">{[row.show_pending && t('Bekleyen'), row.show_active && t('Aktif'), row.show_cancelled && t('İptal')].filter(Boolean).join(' · ')}</span>
              <Button variant="ghost" size="sm" onClick={() => setEditing(row)}>{t('Düzenle')}</Button>
              <Button variant="ghost" size="sm" aria-label={t('Sil')} onClick={() => remove.mutate(row.id)}><Trash2 className="size-4" /></Button>
            </li>
          ))}
        </ul>
      )}
      {editing && (
        <Modal open onClose={() => setEditing(null)} title={editing.id ? t('Durumu düzenle') : t('Yeni durum')}
          footer={<><Button variant="outline" onClick={() => setEditing(null)}>{t('Vazgeç')}</Button><Button loading={save.isPending} onClick={() => save.mutate(editing)}>{t('Kaydet')}</Button></>}>
          <div className="space-y-3">
            <Field label={t('Başlık')} required><Input value={editing.title ?? ''} onChange={(event) => setEditing({ ...editing, title: event.target.value })} /></Field>
            <div className="grid gap-3 sm:grid-cols-2">
              <Field label={t('Renk')}><Input type="color" value={editing.colour ?? '#2563EB'} onChange={(event) => setEditing({ ...editing, colour: event.target.value })} /></Field>
              <Field label={t('Sıra')}><Input type="number" value={editing.sort_order ?? 0} onChange={(event) => setEditing({ ...editing, sort_order: Number(event.target.value) })} /></Field>
            </div>
            <Checkbox label={t('Bekleyen siparişlerde göster')} checked={editing.show_pending ?? false} onChange={(event) => setEditing({ ...editing, show_pending: event.target.checked })} />
            <Checkbox label={t('Aktif siparişlerde göster')} checked={editing.show_active ?? false} onChange={(event) => setEditing({ ...editing, show_active: event.target.checked })} />
            <Checkbox label={t('İptal edilenlerde göster')} checked={editing.show_cancelled ?? false} onChange={(event) => setEditing({ ...editing, show_cancelled: event.target.checked })} />
          </div>
        </Modal>
      )}
    </CardBody>
  )
}

/* ------------------------------------------------ Ticket statuses */

const TICKET_STATUSES: { key: string; label: string; tone: 'warning' | 'success' | 'danger' | 'info' | 'neutral'; note: string }[] = [
  { key: 'open', label: t('Açık'), tone: 'warning', note: t('Müşteri açtı, personel henüz yanıtlamadı.') },
  { key: 'answered', label: t('Yanıtlandı'), tone: 'success', note: t('Son yanıt personelden; müşteri bekleniyor.') },
  { key: 'customer_reply', label: t('Müşteri yanıtı'), tone: 'danger', note: t('Müşteri yanıt verdi; sıra personelde.') },
  { key: 'in_progress', label: t('İşlemde'), tone: 'info', note: t('Personel üzerinde çalışıyor.') },
  { key: 'on_hold', label: t('Beklemede'), tone: 'neutral', note: t('Üçüncü taraf ya da müşteri bekleniyor.') },
  { key: 'closed', label: t('Kapalı'), tone: 'neutral', note: t('Çözüldü; müşteri yanıt yazarsa yeniden açılır.') },
]

export function TicketStatusPanel() {
  return (
    <CardBody className="space-y-4">
      <div><h3 className="font-semibold">{t('Destek Talebi Durumları')}</h3><p className="muted-text text-sm">{t('Talepler bu durumlar arasında otomatik ilerler; otomatik kapatma süresi Sistem Ayarları → Destek bölümünden değiştirilir.')}</p></div>
      <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
        {TICKET_STATUSES.map((status) => (
          <li key={status.key} className="flex items-center gap-3 px-3 py-2 text-sm"><Badge tone={status.tone} dot>{t(status.label)}</Badge><span className="font-mono text-xs">{status.key}</span><span className="muted-text flex-1">{t(status.note)}</span></li>
        ))}
      </ul>
    </CardBody>
  )
}

/* ---------------------------------------------------- Two factor */

interface Staff { id: number; username: string; email: string; first_name: string; last_name: string; two_factor_enabled: boolean; active: boolean }

export function TwoFactorPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { data, isLoading } = useQuery({ queryKey: ['admin', 'staff', 'two-factor'], queryFn: () => fetchData<Staff[]>('/admin/staff', { per_page: 200 }) })
  const reset = useMutation({
    mutationFn: (admin: Staff) => api.post('/admin/staff', { ...admin, reset_two_factor: true }),
    onSuccess: () => { toast.success(t('İki aşamalı doğrulama sıfırlandı')); void queryClient.invalidateQueries({ queryKey: ['admin', 'staff'] }) },
    onError: (error) => toast.error(t('Sıfırlanamadı'), error instanceof ApiError ? error.message : ''),
  })
  return (
    <CardBody className="space-y-4">
      <div><h3 className="font-semibold">{t('İki Aşamalı Doğrulama')}</h3><p className="muted-text text-sm">{t('Her personel kendi doğrulamasını Profilim sayfasından kurar. Telefonunu kaybeden bir personelin doğrulamasını buradan sıfırlayabilirsiniz; bir sonraki girişte yeniden kurması istenir.')}</p></div>
      {isLoading ? <LoadingBlock rows={3} /> : (
        <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
          {(data ?? []).map((admin) => (
            <li key={admin.id} className="flex items-center gap-3 px-3 py-2 text-sm">
              <span className="flex-1"><span className="font-medium">{admin.first_name} {admin.last_name}</span> <span className="muted-text text-xs">{admin.email}</span></span>
              <Badge tone={admin.two_factor_enabled ? 'success' : 'neutral'}>{admin.two_factor_enabled ? t('Etkin') : t('Kapalı')}</Badge>
              {admin.two_factor_enabled && <Button variant="ghost" size="sm" loading={reset.isPending} onClick={() => reset.mutate(admin)}>{t('Sıfırla')}</Button>}
            </li>
          ))}
        </ul>
      )}
    </CardBody>
  )
}

/* ---------------------------------------------------- Storage */

export function StoragePanel({ info }: { info?: { database: string } }) {
  return (
    <CardBody className="space-y-3">
      <h3 className="font-semibold">{t('Depolama Ayarları')}</h3>
      <p className="muted-text text-sm">{t('Yüklenen dosyalar (talep ekleri, indirmeler, faturalar) sunucudaki storage/uploads dizininde tutulur. Dizin ve boyut sınırı ortam değişkenleriyle belirlenir:')}</p>
      <pre className="rounded-lg bg-[var(--surface-2)] p-3 text-xs">{`STORAGE_PATH=storage/uploads      # dosyaların yazılacağı dizin
STORAGE_MAX_UPLOAD_MB=25         # tek dosya üst sınırı`}</pre>
      <p className="muted-text text-xs">{t('Değişiklik için .env dosyasını düzenleyip servisi yeniden başlatın.')}{info?.database ? ` (${t('Veritabanı')}: ${info.database})` : ''}</p>
    </CardBody>
  )
}
