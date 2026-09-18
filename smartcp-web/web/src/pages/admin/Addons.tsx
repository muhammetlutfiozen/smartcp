import { useMemo, useState } from 'react'
import { useParams, Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Key, Kanban, FileBarChart, Puzzle, Plus, Trash2, Send, Eye, RotateCcw,
  Pause, Play, Ban, CheckCircle2, Circle, Receipt,
} from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge, Button, Card, CardBody, Checkbox, EmptyState, Field, Input, LoadingBlock,
  Modal, Select, Textarea, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

/** AddonPage mirrors the AddonPageView the API returns. */
export interface AddonPage {
  module: string
  display_name: string
  slug: string
  title: string
  icon: string
  permission?: string
}

/** usePages lists the screens the active addon modules contribute. */
export function useAddonPages() {
  return useQuery({
    queryKey: ['admin', 'addon-pages'],
    queryFn: () => fetchData<AddonPage[]>('/admin/addon-pages'),
    staleTime: 60_000,
  })
}

/** action invokes one addon action and unwraps the response envelope. */
async function action<T>(module: string, name: string, payload: Record<string, unknown> = {}) {
  const envelope = await api.post<T>(`/admin/addons/${module}/${name}`, payload)
  return envelope.data
}

const ICONS: Record<string, React.ReactNode> = {
  key: <Key className="size-4" />,
  kanban: <Kanban className="size-4" />,
  'file-chart': <FileBarChart className="size-4" />,
}

export default function AdminAddons() {
  const { slug } = useParams()
  const { data: pages, isLoading } = useAddonPages()

  const page = useMemo(
    () => pages?.find((item) => item.slug === slug) ?? pages?.[0],
    [pages, slug],
  )

  if (isLoading) return <LoadingBlock rows={5} />

  if (!pages || pages.length === 0) {
    return (
      <>
        <PageHeader title={t('Eklentiler')} description={t('Etkin eklenti modülü yok.')} />
        <Card>
          <EmptyState
            icon={<Puzzle className="size-6" />}
            title={t('Henüz etkin eklenti yok')}
            description={t('Modüller sayfasındaki Eklentiler sekmesinden bir eklentiyi yapılandırıp etkinleştirin; ekranı burada görünür.')}
            action={
              <Link to="/admin/modules">
                <Button variant="outline">{t('Modüllere git')}</Button>
              </Link>
            }
          />
        </Card>
      </>
    )
  }

  if (!page) return null

  return (
    <>
      <PageHeader title={page.title} description={page.display_name} />
      {page.slug === 'licenses' && <LicensesPanel module={page.module} />}
      {page.slug === 'projects' && <ProjectsPanel module={page.module} />}
      {page.slug === 'scheduled-reports' && <ReportsPanel module={page.module} />}
      {!['licenses', 'projects', 'scheduled-reports'].includes(page.slug) && (
        <Card>
          <EmptyState
            icon={ICONS[page.icon] ?? <Puzzle className="size-6" />}
            title={t('Bu eklentinin özel ekranı yok')}
            description={t('{0} işlemleri API üzerinden çağrılabilir.', { 0: page.display_name })}
          />
        </Card>
      )}
    </>
  )
}

/* ------------------------------------------------------------- Lisanslar */

interface License {
  key: string
  service_id: number
  client_id: number
  product: string
  domains: string[] | null
  ips: string[] | null
  status: string
  valid_until: string
  last_check: string
  check_count: number
  reissue_count: number
  max_domains: number
  notes: string
}

const LICENSE_TONES: Record<string, 'success' | 'warning' | 'danger' | 'neutral'> = {
  active: 'success',
  suspended: 'warning',
  expired: 'danger',
  cancelled: 'neutral',
}

const LICENSE_LABELS: Record<string, string> = {
  active: 'Aktif',
  suspended: t('Askıda'),
  expired: t('Süresi doldu'),
  cancelled: t('İptal'),
}

function LicensesPanel({ module }: { module: string }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState('')
  const [creating, setCreating] = useState(false)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'addon', module, 'licenses', search, status],
    queryFn: () => action<License[]>(module, 'list', { search, status }),
  })

  const invalidate = () =>
    void queryClient.invalidateQueries({ queryKey: ['admin', 'addon', module, 'licenses'] })

  const mutate = useMutation({
    mutationFn: ({ name, payload }: { name: string; payload: Record<string, unknown> }) =>
      action(module, name, payload),
    onSuccess: () => {
      toast.success(t('Lisans güncellendi'))
      invalidate()
    },
    onError: (error) =>
      toast.error(t('İşlem başarısız'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      <Card>
        <CardBody className="space-y-4">
          <div className="flex flex-wrap items-end gap-3">
            <Field label={t('Ara')} className="min-w-48 flex-1">
              <Input
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder={t('Anahtar, ürün veya alan adı')}
              />
            </Field>
            <Field label={t('Durum')} className="w-44">
              <Select value={status} onChange={(event) => setStatus(event.target.value)}>
                <option value="">{t('Tümü')}</option>
                <option value="active">{t('Aktif')}</option>
                <option value="suspended">{t('Askıda')}</option>
                <option value="expired">{t('Süresi doldu')}</option>
                <option value="cancelled">{t('İptal')}</option>
              </Select>
            </Field>
            <Button onClick={() => setCreating(true)}>
              <Plus className="size-4" /> {t('Lisans üret')}</Button>
          </div>

          {isLoading ? (
            <LoadingBlock rows={4} />
          ) : (data ?? []).length === 0 ? (
            <EmptyState
              icon={<Key className="size-6" />}
              title={t('Lisans yok')}
              description={t('Bir ürün için lisans anahtarı üretin; müşteri yazılımı /api/v1/license/check ucundan doğrulayabilir.')}
            />
          ) : (
            <div className="overflow-x-auto rounded-lg border border-[var(--border)]">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-[var(--border)] bg-[var(--surface-2)] text-left">
                    <th className="data-label px-3 py-2">{t('Anahtar')}</th>
                    <th className="data-label px-3 py-2">{t('Ürün')}</th>
                    <th className="data-label px-3 py-2">{t('Alan adları')}</th>
                    <th className="data-label px-3 py-2">{t('Geçerlilik')}</th>
                    <th className="data-label px-3 py-2">{t('Kontrol')}</th>
                    <th className="data-label px-3 py-2">{t('Durum')}</th>
                    <th className="data-label px-3 py-2 text-right">{t('İşlem')}</th>
                  </tr>
                </thead>
                <tbody>
                  {(data ?? []).map((license) => (
                    <tr key={license.key} className="border-b border-[var(--border)] last:border-0">
                      <td className="px-3 py-2 font-mono text-xs">{license.key}</td>
                      <td className="px-3 py-2">{license.product}</td>
                      <td className="muted-text px-3 py-2 text-xs">
                        {(license.domains ?? []).join(', ') || '—'}
                      </td>
                      <td className="px-3 py-2 text-xs">{formatDate(license.valid_until)}</td>
                      <td className="muted-text px-3 py-2 text-xs">
                        {license.check_count > 0
                          ? t('{0} kez · {1}', { 0: license.check_count, 1: formatDate(license.last_check) })
                          : t('hiç')}
                      </td>
                      <td className="px-3 py-2">
                        <Badge tone={LICENSE_TONES[license.status] ?? 'neutral'} dot>
                          {LICENSE_LABELS[license.status] ?? license.status}
                        </Badge>
                      </td>
                      <td className="px-3 py-2">
                        <div className="flex justify-end gap-1">
                          {license.status === 'active' ? (
                            <Button
                              variant="ghost"
                              size="sm"
                              title={t('Askıya al')}
                              onClick={() =>
                                mutate.mutate({ name: 'suspend', payload: { key: license.key } })
                              }
                            >
                              <Pause className="size-4" />
                            </Button>
                          ) : license.status === 'suspended' ? (
                            <Button
                              variant="ghost"
                              size="sm"
                              title={t('Yeniden aç')}
                              onClick={() =>
                                mutate.mutate({ name: 'unsuspend', payload: { key: license.key } })
                              }
                            >
                              <Play className="size-4" />
                            </Button>
                          ) : null}
                          <Button
                            variant="ghost"
                            size="sm"
                            title={t('Yeniden yayınla (alan adı kilidini sıfırlar)')}
                            onClick={() =>
                              mutate.mutate({ name: 'reissue', payload: { key: license.key } })
                            }
                          >
                            <RotateCcw className="size-4" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="sm"
                            title={t('İptal et')}
                            onClick={() =>
                              mutate.mutate({ name: 'cancel', payload: { key: license.key } })
                            }
                          >
                            <Ban className="size-4" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="sm"
                            title={t('Sil')}
                            onClick={() => {
                              if (confirm(t('{0} kalıcı olarak silinsin mi?', { 0: license.key }))) {
                                mutate.mutate({ name: 'delete', payload: { key: license.key } })
                              }
                            }}
                          >
                            <Trash2 className="size-4" />
                          </Button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          <p className="muted-text text-xs">
            {t('Müşteri yazılımı {0} ucuna {1} gönderir. İlk doğrulama anahtarı çağıran alan adına bağlar.', {
              0: 'POST /api/v1/license/check',
              1: '{ "key": "…", "domain": "…" }',
            })}
          </p>
        </CardBody>
      </Card>

      <IssueLicenseModal
        module={module}
        open={creating}
        onClose={() => setCreating(false)}
        onSaved={invalidate}
      />
    </>
  )
}

function IssueLicenseModal({
  module, open, onClose, onSaved,
}: {
  module: string
  open: boolean
  onClose: () => void
  onSaved: () => void
}) {
  const toast = useToast()
  const [form, setForm] = useState({
    product: '', client_id: '', service_id: '', domains: '', valid_until: '', notes: '',
  })

  const issue = useMutation({
    mutationFn: () =>
      action<License>(module, 'issue', {
        product: form.product,
        client_id: Number(form.client_id) || 0,
        service_id: Number(form.service_id) || 0,
        domains: form.domains,
        valid_until: form.valid_until,
        notes: form.notes,
      }),
    onSuccess: (license) => {
      toast.success(t('Lisans üretildi'), license.key)
      setForm({ product: '', client_id: '', service_id: '', domains: '', valid_until: '', notes: '' })
      onSaved()
      onClose()
    },
    onError: (error) =>
      toast.error(t('Üretilemedi'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={t('Lisans üret')}
      description={t('Anahtar üretildikten sonra müşteriye iletilir; ilk doğrulamada alan adına bağlanır.')}
      footer={
        <>
          <Button variant="outline" onClick={onClose}>{t('Vazgeç')}</Button>
          <Button loading={issue.isPending} onClick={() => issue.mutate()}>{t('Üret')}</Button>
        </>
      }
    >
      <div className="space-y-3">
        <Field label={t('Ürün')} required>
          <Input
            value={form.product}
            onChange={(event) => setForm({ ...form, product: event.target.value })}
            placeholder={t('Panel Pro')}
          />
        </Field>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label={t('Müşteri no')}>
            <Input
              type="number"
              value={form.client_id}
              onChange={(event) => setForm({ ...form, client_id: event.target.value })}
            />
          </Field>
          <Field label={t('Hizmet no')}>
            <Input
              type="number"
              value={form.service_id}
              onChange={(event) => setForm({ ...form, service_id: event.target.value })}
            />
          </Field>
        </div>
        <Field label={t('Alan adları')} hint={t('Boş bırakılırsa ilk doğrulamada bağlanır.')}>
          <Input
            value={form.domains}
            onChange={(event) => setForm({ ...form, domains: event.target.value })}
            placeholder={t('musteri.com, test.musteri.com')}
          />
        </Field>
        <Field label={t('Geçerlilik bitişi')} hint={t('Boş bırakılırsa modüldeki varsayılan süre uygulanır.')}>
          <Input
            type="date"
            value={form.valid_until}
            onChange={(event) => setForm({ ...form, valid_until: event.target.value })}
          />
        </Field>
        <Field label={t('Not')}>
          <Textarea
            rows={2}
            value={form.notes}
            onChange={(event) => setForm({ ...form, notes: event.target.value })}
          />
        </Field>
      </div>
    </Modal>
  )
}

/* -------------------------------------------------------------- Projeler */

interface Task {
  id: string
  title: string
  done: boolean
  hours: number
  billable: boolean
  notes: string
}

interface Project {
  id: string
  title: string
  client_id: number
  status: string
  notes: string
  hourly_rate: number
  tasks: Task[] | null
  invoice_id?: number
  invoice_number?: string
  due_date?: string
  created_at: string
  totals: {
    tasks: number
    done_tasks: number
    hours: number
    billable_hours: number
    billable_value: number
  }
}

const PROJECT_STATUSES: { id: string; label: string; tone: 'neutral' | 'info' | 'warning' | 'success' | 'danger' }[] = [
  { id: 'open', label: t('Açık'), tone: 'neutral' },
  { id: 'in_progress', label: t('Devam ediyor'), tone: 'info' },
  { id: 'blocked', label: t('Beklemede'), tone: 'warning' },
  { id: 'completed', label: t('Tamamlandı'), tone: 'success' },
  { id: 'cancelled', label: t('İptal'), tone: 'danger' },
]

function ProjectsPanel({ module }: { module: string }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [status, setStatus] = useState('')
  const [creating, setCreating] = useState(false)
  const [openProject, setOpenProject] = useState<string | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'addon', module, 'projects', status],
    queryFn: () => action<Project[]>(module, 'list', { status }),
  })

  const invalidate = () =>
    void queryClient.invalidateQueries({ queryKey: ['admin', 'addon', module, 'projects'] })

  const mutate = useMutation({
    mutationFn: ({ name, payload }: { name: string; payload: Record<string, unknown> }) =>
      action(module, name, payload),
    onSuccess: () => invalidate(),
    onError: (error) =>
      toast.error(t('İşlem başarısız'), error instanceof ApiError ? error.message : ''),
  })

  const projects = data ?? []
  const active = projects.find((project) => project.id === openProject) ?? null

  return (
    <>
      <Card>
        <CardBody className="space-y-4">
          <div className="flex flex-wrap items-end gap-3">
            <Field label={t('Durum')} className="w-52">
              <Select value={status} onChange={(event) => setStatus(event.target.value)}>
                <option value="">{t('Tümü')}</option>
                {PROJECT_STATUSES.map((item) => (
                  <option key={item.id} value={item.id}>{item.label}</option>
                ))}
              </Select>
            </Field>
            <Button onClick={() => setCreating(true)}>
              <Plus className="size-4" /> {t('Proje aç')}</Button>
          </div>

          {isLoading ? (
            <LoadingBlock rows={3} />
          ) : projects.length === 0 ? (
            <EmptyState
              icon={<Kanban className="size-6" />}
              title={t('Proje yok')}
              description={t('Müşteri işlerini görevlere bölün, faturalanabilir saatleri işleyin ve tamamlandığında faturalandırın.')}
            />
          ) : (
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
              {projects.map((project) => {
                const state = PROJECT_STATUSES.find((item) => item.id === project.status)
                return (
                  <button
                    key={project.id}
                    type="button"
                    onClick={() => setOpenProject(project.id)}
                    className="rounded-xl border border-[var(--border)] p-4 text-left transition-colors hover:border-[var(--primary)]/50"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <h3 className="truncate font-medium">{project.title}</h3>
                      <Badge tone={state?.tone ?? 'neutral'} dot>{state?.label ?? project.status}</Badge>
                    </div>
                    <p className="muted-text mt-1 font-mono text-xs">{project.id}</p>
                    <div className="muted-text mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs">
                      <span>{project.totals.done_tasks}/{project.totals.tasks} {t('görev')}</span>
                      <span>{project.totals.hours.toFixed(1)} {t('saat')}</span>
                      <span>{project.totals.billable_hours.toFixed(1)} {t('saat faturalanabilir')}</span>
                    </div>
                    {project.invoice_number && (
                      <p className="mt-2 flex items-center gap-1 text-xs text-[var(--success)]">
                        <Receipt className="size-3" /> {project.invoice_number}
                      </p>
                    )}
                  </button>
                )
              })}
            </div>
          )}
        </CardBody>
      </Card>

      <NewProjectModal
        module={module}
        open={creating}
        onClose={() => setCreating(false)}
        onSaved={invalidate}
      />

      <ProjectModal
        project={active}
        onClose={() => setOpenProject(null)}
        onAction={(name, payload) => mutate.mutate({ name, payload })}
        busy={mutate.isPending}
      />
    </>
  )
}

function NewProjectModal({
  module, open, onClose, onSaved,
}: {
  module: string
  open: boolean
  onClose: () => void
  onSaved: () => void
}) {
  const toast = useToast()
  const [form, setForm] = useState({ title: '', client_id: '', hourly_rate: '', due_date: '', notes: '' })

  const create = useMutation({
    mutationFn: () =>
      action<Project>(module, 'create', {
        title: form.title,
        client_id: Number(form.client_id) || 0,
        hourly_rate: Number(form.hourly_rate) || 0,
        due_date: form.due_date,
        notes: form.notes,
      }),
    onSuccess: () => {
      toast.success(t('Proje açıldı'))
      setForm({ title: '', client_id: '', hourly_rate: '', due_date: '', notes: '' })
      onSaved()
      onClose()
    },
    onError: (error) => toast.error(t('Açılamadı'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={t('Proje aç')}
      footer={
        <>
          <Button variant="outline" onClick={onClose}>{t('Vazgeç')}</Button>
          <Button loading={create.isPending} onClick={() => create.mutate()}>{t('Aç')}</Button>
        </>
      }
    >
      <div className="space-y-3">
        <Field label={t('Başlık')} required>
          <Input
            value={form.title}
            onChange={(event) => setForm({ ...form, title: event.target.value })}
          />
        </Field>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label={t('Müşteri no')} hint={t('Faturalandırma için gerekir.')}>
            <Input
              type="number"
              value={form.client_id}
              onChange={(event) => setForm({ ...form, client_id: event.target.value })}
            />
          </Field>
          <Field label={t('Saatlik ücret')} hint={t('Boşsa modül varsayılanı kullanılır.')}>
            <Input
              type="number"
              value={form.hourly_rate}
              onChange={(event) => setForm({ ...form, hourly_rate: event.target.value })}
            />
          </Field>
        </div>
        <Field label={t('Termin')}>
          <Input
            type="date"
            value={form.due_date}
            onChange={(event) => setForm({ ...form, due_date: event.target.value })}
          />
        </Field>
        <Field label={t('Not')}>
          <Textarea
            rows={2}
            value={form.notes}
            onChange={(event) => setForm({ ...form, notes: event.target.value })}
          />
        </Field>
      </div>
    </Modal>
  )
}

function ProjectModal({
  project, onClose, onAction, busy,
}: {
  project: Project | null
  onClose: () => void
  onAction: (name: string, payload: Record<string, unknown>) => void
  busy: boolean
}) {
  const [task, setTask] = useState({ title: '', hours: '', billable: true })

  if (!project) return null

  return (
    <Modal
      open
      onClose={onClose}
      size="lg"
      title={project.title}
      description={t('{0} saat · {1} saat faturalanabilir', { 0: project.totals.hours.toFixed(1), 1: project.totals.billable_hours.toFixed(1) })}
      footer={
        <>
          <Button variant="outline" onClick={onClose}>{t('Kapat')}</Button>
          {!project.invoice_id && (
            <Button
              variant="outline"
              loading={busy}
              onClick={() => onAction('invoice', { id: project.id })}
            >
              <Receipt className="size-4" /> {t('Faturalandır')}</Button>
          )}
        </>
      }
    >
      <div className="space-y-4">
        <Field label={t('Durum')}>
          <Select
            value={project.status}
            onChange={(event) => onAction('update', { id: project.id, status: event.target.value })}
          >
            {PROJECT_STATUSES.map((item) => (
              <option key={item.id} value={item.id}>{item.label}</option>
            ))}
          </Select>
        </Field>

        {project.invoice_number && (
          <p className="text-sm text-[var(--success)]">
            {t('Faturalandırıldı:')}{' '}{project.invoice_number}
          </p>
        )}

        <div className="space-y-2">
          <h4 className="data-label">{t('Görevler')}</h4>
          {(project.tasks ?? []).length === 0 && (
            <p className="muted-text text-sm">{t('Henüz görev yok.')}</p>
          )}
          {(project.tasks ?? []).map((item) => (
            <div
              key={item.id}
              className="flex items-center gap-3 rounded-lg border border-[var(--border)] px-3 py-2"
            >
              <button
                type="button"
                title={item.done ? t('Geri al') : t('Tamamlandı işaretle')}
                onClick={() => onAction('toggle_task', { project_id: project.id, task_id: item.id })}
              >
                {item.done ? (
                  <CheckCircle2 className="size-4 text-[var(--success)]" />
                ) : (
                  <Circle className="muted-text size-4" />
                )}
              </button>
              <span className={item.done ? 'muted-text flex-1 line-through' : 'flex-1'}>
                {item.title}
              </span>
              <span className="muted-text text-xs">{item.hours.toFixed(1)} {t('sa')}</span>
              {item.billable && <Badge tone="info">{t('faturalanabilir')}</Badge>}
              <Button
                variant="ghost"
                size="sm"
                title={t('Görevi sil')}
                onClick={() => onAction('delete_task', { project_id: project.id, task_id: item.id })}
              >
                <Trash2 className="size-4" />
              </Button>
            </div>
          ))}
        </div>

        <div className="flex flex-wrap items-end gap-2 border-t border-[var(--border)] pt-3">
          <Field label={t('Yeni görev')} className="min-w-40 flex-1">
            <Input
              value={task.title}
              onChange={(event) => setTask({ ...task, title: event.target.value })}
              placeholder={t('Görev başlığı')}
            />
          </Field>
          <Field label={t('Saat')} className="w-24">
            <Input
              type="number"
              step="0.25"
              value={task.hours}
              onChange={(event) => setTask({ ...task, hours: event.target.value })}
            />
          </Field>
          <Checkbox
            label={t('Faturalanabilir')}
            checked={task.billable}
            onChange={(event) => setTask({ ...task, billable: event.target.checked })}
          />
          <Button
            disabled={!task.title.trim()}
            onClick={() => {
              onAction('add_task', {
                project_id: project.id,
                title: task.title,
                hours: Number(task.hours) || 0,
                billable: task.billable,
              })
              setTask({ title: '', hours: '', billable: true })
            }}
          >
            <Plus className="size-4" /> {t('Ekle')}</Button>
        </div>
      </div>
    </Modal>
  )
}

/* ---------------------------------------------------- Zamanlanmış raporlar */

interface Figure {
  label: string
  value: string
}

interface Report {
  id: string
  frequency: string
  from: string
  to: string
  recipients: string[] | null
  delivered: boolean
  error?: string
  summary: Figure[] | null
  generated_at: string
}

function ReportsPanel({ module }: { module: string }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [preview, setPreview] = useState<Report | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'addon', module, 'reports'],
    queryFn: () => action<Report[]>(module, 'list'),
  })

  const invalidate = () =>
    void queryClient.invalidateQueries({ queryKey: ['admin', 'addon', module, 'reports'] })

  const run = useMutation({
    mutationFn: () => action<Report>(module, 'run'),
    onSuccess: (report) => {
      toast.success(t('Rapor gönderildi'), (report.recipients ?? []).join(', '))
      invalidate()
    },
    onError: (error) =>
      toast.error(t('Gönderilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const runPreview = useMutation({
    mutationFn: () => action<Report>(module, 'preview'),
    onSuccess: (report) => setPreview(report),
    onError: (error) =>
      toast.error(t('Önizlenemedi'), error instanceof ApiError ? error.message : ''),
  })

  const remove = useMutation({
    mutationFn: (id: string) => action(module, 'delete', { id }),
    onSuccess: invalidate,
  })

  return (
    <>
      <Card>
        <CardBody className="space-y-4">
          <div className="flex flex-wrap gap-2">
            <Button loading={runPreview.isPending} variant="outline" onClick={() => runPreview.mutate()}>
              <Eye className="size-4" /> {t('Önizle')}</Button>
            <Button loading={run.isPending} onClick={() => run.mutate()}>
              <Send className="size-4" /> {t('Şimdi gönder')}</Button>
          </div>
          <p className="muted-text text-sm">
            {t('Raporlar {0} otomasyon görevinde, modülde seçilen sıklıkta üretilir. Alıcılar ve içerik Modüller → Eklentiler sayfasından ayarlanır.', { 0: 'addons.cron' })}
          </p>

          {isLoading ? (
            <LoadingBlock rows={3} />
          ) : (data ?? []).length === 0 ? (
            <EmptyState
              icon={<FileBarChart className="size-6" />}
              title={t('Henüz rapor üretilmedi')}
              description={t('Önizleyerek içeriği görebilir, hazır olduğunuzda gönderebilirsiniz.')}
            />
          ) : (
            <div className="space-y-2">
              {(data ?? []).map((report) => (
                <div
                  key={report.id}
                  className="flex flex-wrap items-center gap-3 rounded-lg border border-[var(--border)] px-3 py-2"
                >
                  <Badge tone={report.delivered ? 'success' : 'danger'} dot>
                    {report.delivered ? t('Gönderildi') : t('Başarısız')}
                  </Badge>
                  <span className="text-sm">{formatDate(report.generated_at)}</span>
                  <span className="muted-text text-xs">
                    {formatDate(report.from)} – {formatDate(report.to)}
                  </span>
                  <span className="muted-text flex-1 truncate text-xs">
                    {(report.recipients ?? []).join(', ')}
                  </span>
                  {report.error && (
                    <span className="text-xs text-[var(--danger)]">{report.error}</span>
                  )}
                  <Button variant="ghost" size="sm" onClick={() => setPreview(report)}>
                    <Eye className="size-4" />
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => remove.mutate(report.id)}>
                    <Trash2 className="size-4" />
                  </Button>
                </div>
              ))}
            </div>
          )}
        </CardBody>
      </Card>

      <Modal
        open={preview !== null}
        onClose={() => setPreview(null)}
        title={t('Rapor özeti')}
        description={
          preview ? `${formatDate(preview.from)} – ${formatDate(preview.to)}` : undefined
        }
        footer={<Button variant="outline" onClick={() => setPreview(null)}>{t('Kapat')}</Button>}
      >
        <div className="space-y-1">
          {(preview?.summary ?? []).map((figure) => (
            <div
              key={figure.label}
              className="flex justify-between border-b border-[var(--border)] py-1.5 text-sm last:border-0"
            >
              <span className="muted-text">{figure.label}</span>
              <span className="font-medium">{figure.value}</span>
            </div>
          ))}
        </div>
      </Modal>
    </>
  )
}

/** formatDate renders an API timestamp, tolerating the zero value. */
function formatDate(value?: string) {
  if (!value) return '—'
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime()) || parsed.getFullYear() < 1970) return '—'
  return parsed.toLocaleDateString('tr-TR', { day: '2-digit', month: 'short', year: 'numeric' })
}
