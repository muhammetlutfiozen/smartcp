import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Server, Globe, CreditCard, Bell, ShieldAlert, Puzzle, CheckCircle2, Settings2, Play,
  Power, PowerOff,
} from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { useAuth } from '@/hooks/useAuth'
import { cn } from '@/lib/cn'
import {
  Badge, Button, Card, CardBody, Checkbox, Field, Input, LoadingBlock, Modal,
  Select, Tabs, Textarea, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

interface ModuleField {
  name: string
  label: string
  type: 'text' | 'password' | 'textarea' | 'checkbox' | 'dropdown' | 'number'
  default?: string
  description?: string
  options?: string[]
  required: boolean
  sensitive: boolean
}

interface ModuleView {
  name: string
  display_name: string
  kind: string
  version: string
  author: string
  description: string
  fields: ModuleField[] | null
  capabilities: string[] | null
  whmcs_equivalent?: string[] | null
  configured: boolean
  active: boolean
  test_mode: boolean
  settings?: Record<string, unknown>
}

const KINDS = [
  { id: 'server', label: t('Sunucu Modülleri'), icon: Server, hint: t('Hosting ve VPS sağlama') },
  { id: 'registrar', label: t('Kayıt Firmaları'), icon: Globe, hint: t('Alan adı kayıt ve transfer') },
  { id: 'gateway', label: t('Ödeme Yöntemleri'), icon: CreditCard, hint: t('Tahsilat ve iade') },
  { id: 'notification', label: t('Bildirimler'), icon: Bell, hint: t('Slack, Telegram, SMS') },
  { id: 'fraud', label: t('Dolandırıcılık Kontrolü'), icon: ShieldAlert, hint: t('Sipariş risk analizi') },
  { id: 'addon', label: t('Eklentiler'), icon: Puzzle, hint: t('Ek özellikler') },
]

export default function AdminModules() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [kind, setKind] = useTabParam('server')
  const [editing, setEditing] = useState<ModuleView | null>(null)
  const { can } = useAuth()

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'modules', kind],
    queryFn: () => fetchData<ModuleView[]>('/admin/modules', { kind }),
  })

  const toggle = useMutation({
    mutationFn: (payload: { kind: string; module: string; active: boolean }) =>
      api.post('/admin/modules/toggle', payload),
    onSuccess: () => {
      toast.success(t('Modül durumu güncellendi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'modules'] })
    },
    onError: (error) =>
      toast.error(t('Güncellenemedi'), error instanceof ApiError ? error.message : ''),
  })

  const active = KINDS.find((item) => item.id === kind)

  return (
    <>
      <PageHeader
        title={t('Modüller')}
        description={t('WHMCS modüllerinin Smart CP karşılıkları. Her modül tek tıkla yapılandırılır.')}
      />

      <Card>
        <Tabs
          tabs={[
            ...KINDS.map((item) => ({ id: item.id, label: item.label })),
            { id: 'mapping', label: t('WHMCS eşlemesi') },
          ]}
          active={kind}
          onChange={setKind}
        />
        {kind === 'mapping' ? (
          <WHMCSMapping />
        ) : (
        <CardBody>
          {active && <p className="muted-text mb-4 text-sm">{active.hint}</p>}

          {isLoading ? (
            <LoadingBlock rows={4} />
          ) : (
            <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
              {data?.map((module) => (
                <ModuleCard
                  key={module.name}
                  module={module}
                  editable={can('modules.manage')}
                  onEdit={() => setEditing(module)}
                  onToggle={(active) =>
                    toggle.mutate({ kind: module.kind, module: module.name, active })
                  }
                  toggling={toggle.isPending}
                />
              ))}
            </div>
          )}
        </CardBody>
        )}
      </Card>

      <ModuleModal module={editing} kind={kind} onClose={() => setEditing(null)} />
    </>
  )
}

const KIND_LABELS: Record<string, string> = {
  server: t('Sunucu modülleri'),
  registrar: t('Kayıt firmaları'),
  gateway: t('Ödeme yöntemleri'),
  notification: t('Bildirim kanalları'),
  fraud: t('Dolandırıcılık kontrolü'),
  addon: 'Eklentiler',
}

/** WHMCSMapping shows which legacy WHMCS module name each Smart CP module
 *  takes over during an import, so an operator can predict the migration. */
function WHMCSMapping() {
  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'whmcs-mapping'],
    queryFn: () => fetchData<Record<string, Record<string, string>>>('/admin/modules/whmcs-mapping'),
  })

  if (isLoading) return <LoadingBlock rows={6} />

  const groups = Object.entries(data ?? {})

  return (
    <CardBody className="space-y-6">
      <p className="muted-text text-sm">
        {t('Aktarım sırasında soldaki WHMCS modül adı sağdaki Smart CP modülüne çevrilir. Listede olmayan modüller {0} olarak atanır.', { 0: 'manual' })}
      </p>

      {groups.map(([kind, mapping]) => {
        const pairs = Object.entries(mapping).filter(([legacy, target]) => legacy !== target)
        if (pairs.length === 0) return null
        return (
          <section key={kind}>
            <h3 className="data-label mb-2">{KIND_LABELS[kind] ?? kind}</h3>
            <div className="overflow-x-auto rounded-lg border border-[var(--border)]">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-[var(--border)] bg-[var(--surface-2)] text-left">
                    <th className="data-label px-4 py-2">{t('WHMCS modülü')}</th>
                    <th className="data-label px-4 py-2">{t('Smart CP karşılığı')}</th>
                  </tr>
                </thead>
                <tbody>
                  {pairs.map(([legacy, target]) => (
                    <tr key={legacy} className="border-b border-[var(--border)] last:border-0">
                      <td className="px-4 py-2 font-mono text-xs">{legacy}</td>
                      <td className="px-4 py-2 font-mono text-xs">{target}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        )
      })}
    </CardBody>
  )
}

function ModuleCard({
  module, editable, onEdit, onToggle, toggling,
}: {
  module: ModuleView
  editable: boolean
  onEdit: () => void
  onToggle: (active: boolean) => void
  toggling: boolean
}) {
  return (
    <div
      className={cn(
        'flex flex-col rounded-xl border p-4 transition-colors',
        module.configured && module.active
          ? 'border-[var(--primary)]/40 bg-[var(--info-bg)]/40'
          : 'border-[var(--border)]',
      )}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <h3 className="truncate font-medium">{module.display_name}</h3>
          <p className="muted-text font-mono text-xs">{module.name}</p>
        </div>
        {module.configured ? (
          <Badge tone={module.active ? 'success' : 'neutral'} dot>
            {module.active ? t('Aktif') : t('Kapalı')}
          </Badge>
        ) : (
          <Badge tone="neutral">{t('Kurulmadı')}</Badge>
        )}
      </div>

      <p className="muted-text mt-2 line-clamp-3 flex-1 text-sm">{module.description}</p>

      {(module.whmcs_equivalent ?? []).filter(Boolean).length > 0 && (
        <p className="muted-text mt-3 text-xs">
          {t('WHMCS karşılığı:')}{' '}
          <span className="font-mono">{(module.whmcs_equivalent ?? []).filter(Boolean).join(', ')}</span>
        </p>
      )}

      {(module.capabilities ?? []).length > 0 && (
        <div className="mt-3 flex flex-wrap gap-1">
          {(module.capabilities ?? []).slice(0, 4).map((capability) => (
            <span
              key={capability}
              className="rounded bg-[var(--muted)] px-1.5 py-0.5 font-mono text-2xs"
            >
              {capability}
            </span>
          ))}
          {(module.capabilities ?? []).length > 4 && (
            <span className="muted-text text-2xs">+{(module.capabilities ?? []).length - 4}</span>
          )}
        </div>
      )}

      {editable && module.kind !== 'server' && (
        <div className="mt-4 space-y-2">
          <Button variant="outline" size="sm" className="w-full justify-center" onClick={onEdit}>
            <Settings2 className="size-4" />
            {module.configured ? t('Yapılandırmayı düzenle') : t('Yapılandır')}
          </Button>
          {module.configured && (
            <Button
              variant={module.active ? 'outline' : 'primary'}
              size="sm"
              className="w-full justify-center"
              loading={toggling}
              onClick={() => onToggle(!module.active)}
            >
              {module.active ? (
                <>
                  <PowerOff className="size-4" /> {t('Devre dışı bırak')}</>
              ) : (
                <>
                  <Power className="size-4" /> {t('Etkinleştir')}</>
              )}
            </Button>
          )}
        </div>
      )}
      {module.kind === 'server' && (
        <p className="muted-text mt-4 text-xs">
          {t('Sunucu modülleri “Sunucular” sayfasından yapılandırılır.')}</p>
      )}
    </div>
  )
}

function ModuleModal({
  module, kind, onClose,
}: {
  module: ModuleView | null
  kind: string
  onClose: () => void
}) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [values, setValues] = useState<Record<string, string | boolean>>({})
  const [active, setActive] = useState(true)
  const [testMode, setTestMode] = useState(false)
  const [initialised, setInitialised] = useState('')

  // Seed the form the first time a module opens.
  if (module && initialised !== module.name) {
    const seeded: Record<string, string | boolean> = {}
    for (const field of module.fields ?? []) {
      const stored = module.settings?.[field.name]
      seeded[field.name] =
        field.type === 'checkbox'
          ? stored === true || stored === '1' || stored === 'true'
          : ((stored as string) ?? field.default ?? '')
    }
    setValues(seeded)
    setActive(module.configured ? module.active : true)
    setTestMode(module.test_mode)
    setInitialised(module.name)
  }

  const save = useMutation({
    mutationFn: () =>
      api.post('/admin/modules', {
        module: module?.name,
        kind,
        active,
        test_mode: testMode,
        settings: values,
      }),
    onSuccess: () => {
      toast.success(t('Modül kaydedildi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'modules'] })
      onClose()
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const test = useMutation({
    mutationFn: () => api.post<{ ok: boolean }>('/admin/modules/test', { kind, module: module?.name }),
    onSuccess: (result) => toast.success(t('Test başarılı'), result.message),
    onError: (error) =>
      toast.error(t('Test başarısız'), error instanceof ApiError ? error.message : ''),
  })

  if (!module) return null

  return (
    <Modal
      open={!!module}
      onClose={onClose}
      title={module.display_name}
      description={module.description}
      size="lg"
      footer={
        <>
          {module.configured && (
            <Button variant="outline" onClick={() => test.mutate()} loading={test.isPending}>
              <Play className="size-4" />
              {t('Bağlantıyı test et')}</Button>
          )}
          <Button variant="ghost" onClick={onClose}>
            {t('Vazgeç')}</Button>
          <Button onClick={() => save.mutate()} loading={save.isPending}>
            <CheckCircle2 className="size-4" />
            {t('Kaydet')}</Button>
        </>
      }
    >
      <div className="space-y-4">
        {(module.fields ?? []).map((field) => {
          const value = values[field.name]
          const id = `module-${field.name}`

          if (field.type === 'checkbox') {
            return (
              <Checkbox
                key={field.name}
                label={field.label}
                description={field.description}
                checked={value === true}
                onChange={(event) =>
                  setValues((current) => ({ ...current, [field.name]: event.target.checked }))
                }
              />
            )
          }

          return (
            <Field
              key={field.name}
              label={field.label}
              htmlFor={id}
              required={field.required}
              hint={field.description}
            >
              {field.type === 'textarea' ? (
                <Textarea
                  id={id}
                  value={String(value ?? '')}
                  onChange={(event) =>
                    setValues((current) => ({ ...current, [field.name]: event.target.value }))
                  }
                />
              ) : field.type === 'dropdown' ? (
                <Select
                  id={id}
                  value={String(value ?? '')}
                  onChange={(event) =>
                    setValues((current) => ({ ...current, [field.name]: event.target.value }))
                  }
                >
                  {field.options?.map((option) => (
                    <option key={option} value={option}>
                      {option || '—'}
                    </option>
                  ))}
                </Select>
              ) : (
                <Input
                  id={id}
                  type={field.type === 'password' ? 'password' : field.type === 'number' ? 'number' : 'text'}
                  autoComplete="off"
                  value={String(value ?? '')}
                  placeholder={field.sensitive ? t('Değiştirmek için yeni değeri girin') : undefined}
                  onChange={(event) =>
                    setValues((current) => ({ ...current, [field.name]: event.target.value }))
                  }
                />
              )}
            </Field>
          )
        })}

        <div className="space-y-2 border-t border-[var(--border)] pt-4">
          <Checkbox
            label={t('Modül aktif')}
            description={t('Kapalıyken müşterilere gösterilmez.')}
            checked={active}
            onChange={(event) => setActive(event.target.checked)}
          />
          {(kind === 'gateway' || kind === 'registrar') && (
            <Checkbox
              label={t('Test / sandbox modu')}
              description={t('Gerçek para hareketi veya kayıt yapılmaz.')}
              checked={testMode}
              onChange={(event) => setTestMode(event.target.checked)}
            />
          )}
        </div>
      </div>
    </Modal>
  )
}
