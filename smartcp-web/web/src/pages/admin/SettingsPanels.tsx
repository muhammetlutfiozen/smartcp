import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, KeyRound, Plus, Trash2 } from 'lucide-react'
import {
  Badge,
  Button,
  CardBody,
  Checkbox,
  EmptyState,
  Field,
  Input,
  LoadingBlock,
  Modal,
  Select,
  Textarea,
  useToast,
} from '@/components/ui'
import { useCollection } from '@/hooks/useCollection'
import { ApiError, api, fetchData } from '@/lib/api'
import { dateTime } from '@/lib/format'
import { t } from '@/i18n'

/* ------------------------------------------------------------------ */
/* Custom fields                                                       */
/* ------------------------------------------------------------------ */

interface CustomField {
  id: number
  type: string
  rel_id: number
  field_name: string
  field_type: string
  description: string
  options: string[] | null
  validation_regex: string
  admin_only: boolean
  required: boolean
  show_on_order: boolean
  show_on_invoice: boolean
  sort_order: number
}

const FIELD_SCOPES: Record<string, string> = {
  client: t('Müşteri hesabı'),
  product: t('Ürün'),
  domain: t('Alan adı'),
  support: 'Destek talebi',
  order: t('Sipariş'),
}

const FIELD_TYPES: Record<string, string> = {
  text: t('Metin'),
  password: t('Şifre'),
  dropdown: t('Açılır liste'),
  tickbox: 'Onay kutusu',
  textarea: 'Uzun metin',
  link: t('Bağlantı'),
  date: 'Tarih',
}

export function CustomFieldsPanel() {
  const { rows, loading, save, remove } = useCollection<CustomField>(
    'custom-fields',
    '/admin/custom-fields',
  )
  const [editing, setEditing] = useState<(Partial<CustomField> & { optionText?: string }) | null>(
    null,
  )

  if (loading) return <LoadingBlock />

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">{t('Özel alanlar')}</h3>
            <p className="muted-text text-sm">
              {t('Hesap, ürün, alan adı ve destek kayıtlarına kendi alanlarınızı ekleyin.')}</p>
          </div>
          <Button
            size="sm"
            onClick={() =>
              setEditing({
                type: 'client',
                field_type: 'text',
                field_name: '',
                description: '',
                required: false,
                admin_only: false,
                show_on_order: false,
                optionText: '',
              })
            }
          >
            <Plus className="size-4" /> {t('Alan ekle')}</Button>
        </div>

        {rows.length === 0 ? (
          <p className="muted-text text-sm">{t('Tanımlı özel alan yok.')}</p>
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {rows.map((field) => (
              <li key={field.id} className="flex flex-wrap items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{field.field_name}</p>
                  <p className="muted-text text-sm">
                    {FIELD_SCOPES[field.type] ?? field.type} ·{' '}
                    {FIELD_TYPES[field.field_type] ?? field.field_type}
                    {field.required && t(' · zorunlu')}
                    {field.admin_only && t(' · yalnızca yönetici')}
                  </p>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    setEditing({ ...field, optionText: (field.options ?? []).join('\n') })
                  }
                >
                  {t('Düzenle')}</Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(field.id)}
                  aria-label={t('{0} alanını sil', { 0: field.field_name })}
                >
                  <Trash2 className="size-4" />
                </Button>
              </li>
            ))}
          </ul>
        )}
      </CardBody>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Özel alanı düzenle') : t('Yeni özel alan')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() => {
                if (!editing) return
                const { optionText, ...field } = editing
                save.mutate(
                  {
                    ...field,
                    options: (optionText ?? '')
                      .split('\n')
                      .map((line) => line.trim())
                      .filter(Boolean),
                  },
                  { onSuccess: () => setEditing(null) },
                )
              }}
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('Alan adı')} htmlFor="cf-name" required>
                <Input
                  id="cf-name"
                  value={editing.field_name ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, field_name: event.target.value })
                  }
                />
              </Field>
              <Field label={t('Kapsam')} htmlFor="cf-scope">
                <Select
                  id="cf-scope"
                  value={editing.type ?? 'client'}
                  onChange={(event) => setEditing({ ...editing, type: event.target.value })}
                >
                  {Object.entries(FIELD_SCOPES).map(([key, label]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label={t('Alan tipi')} htmlFor="cf-type">
                <Select
                  id="cf-type"
                  value={editing.field_type ?? 'text'}
                  onChange={(event) =>
                    setEditing({ ...editing, field_type: event.target.value })
                  }
                >
                  {Object.entries(FIELD_TYPES).map(([key, label]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field
                label={t('İlgili kayıt no')}
                htmlFor="cf-rel"
                hint={t('Ürün/departman id\'si; 0 = hepsi')}
              >
                <Input
                  id="cf-rel"
                  type="number"
                  value={editing.rel_id ?? 0}
                  onChange={(event) =>
                    setEditing({ ...editing, rel_id: Number(event.target.value) })
                  }
                />
              </Field>
            </div>
            <Field label={t('Açıklama')} htmlFor="cf-desc">
              <Input
                id="cf-desc"
                value={editing.description ?? ''}
                onChange={(event) => setEditing({ ...editing, description: event.target.value })}
              />
            </Field>
            {editing.field_type === 'dropdown' && (
              <Field label={t('Seçenekler')} htmlFor="cf-options" hint={t('Her satıra bir seçenek.')}>
                <Textarea
                  id="cf-options"
                  rows={4}
                  value={editing.optionText ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, optionText: event.target.value })
                  }
                />
              </Field>
            )}
            <Field
              label={t('Doğrulama deseni')}
              htmlFor="cf-regex"
              hint={t('İsteğe bağlı düzenli ifade.')}
            >
              <Input
                id="cf-regex"
                className="font-mono text-xs"
                value={editing.validation_regex ?? ''}
                onChange={(event) =>
                  setEditing({ ...editing, validation_regex: event.target.value })
                }
              />
            </Field>
            <div className="grid gap-2 sm:grid-cols-2">
              <Checkbox
                label={t('Zorunlu')}
                checked={editing.required ?? false}
                onChange={(event) => setEditing({ ...editing, required: event.target.checked })}
              />
              <Checkbox
                label={t('Yalnızca yönetici görür')}
                checked={editing.admin_only ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, admin_only: event.target.checked })
                }
              />
              <Checkbox
                label={t('Sipariş formunda sorulur')}
                checked={editing.show_on_order ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, show_on_order: event.target.checked })
                }
              />
              <Checkbox
                label={t('Faturada gösterilir')}
                checked={editing.show_on_invoice ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, show_on_invoice: event.target.checked })
                }
              />
            </div>
          </div>
        )}
      </Modal>
    </>
  )
}

/* ------------------------------------------------------------------ */
/* Notification rules                                                  */
/* ------------------------------------------------------------------ */

interface NotificationRule {
  id: number
  name: string
  event_type: string
  provider: string
  recipients: string[] | null
  active: boolean
}

const PROVIDERS: Record<string, string> = {
  email: 'E-posta',
  slack: 'Slack',
  telegram: 'Telegram',
  discord: 'Discord',
  webhook: 'Webhook',
  twilio: 'SMS (Twilio)',
  netgsm: 'SMS (NetGSM)',
}

export function NotificationRulesPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<
    (Partial<NotificationRule> & { recipientText?: string }) | null
  >(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'notification-rules'],
    queryFn: () =>
      fetchData<{ rules: NotificationRule[]; events: { key: string; label: string }[] }>(
        '/admin/notification-rules',
      ),
  })

  // A rule sends through the module configured on the Modules page; the
  // editor says so when that module is missing, so a rule is never created
  // against a channel that cannot deliver.
  const { data: channels } = useQuery({
    queryKey: ['admin', 'modules', 'notification'],
    queryFn: () =>
      fetchData<{ name: string; configured: boolean; active: boolean }[]>('/admin/modules', {
        kind: 'notification',
      }),
  })
  const channelState = (provider: string) => {
    if (provider === 'email') return 'ready' as const
    const channel = channels?.find((item) => item.name === provider)
    if (!channel?.configured) return 'unconfigured' as const
    return channel.active ? ('ready' as const) : ('inactive' as const)
  }

  const save = useMutation({
    mutationFn: (rule: Partial<NotificationRule>) => api.post('/admin/notification-rules', rule),
    onSuccess: () => {
      toast.success(t('Kural kaydedildi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'notification-rules'] })
      setEditing(null)
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const remove = useMutation({
    mutationFn: (id: number) => api.delete(`/admin/notification-rules/${id}`),
    onSuccess: () => {
      toast.success(t('Kural silindi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'notification-rules'] })
    },
  })

  if (isLoading) return <LoadingBlock />

  const rules = data?.rules ?? []
  const events = data?.events ?? []

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">{t('Bildirim kuralları')}</h3>
            <p className="muted-text text-sm">
              {t('Sistem olaylarını Slack, Telegram, SMS veya e-posta ile ekibe iletin.')}</p>
          </div>
          <Button
            size="sm"
            onClick={() =>
              setEditing({
                name: '',
                event_type: events[0]?.key ?? '',
                provider: 'email',
                active: true,
                recipientText: '',
              })
            }
          >
            <Plus className="size-4" /> {t('Kural ekle')}</Button>
        </div>

        {rules.length === 0 ? (
          <p className="muted-text text-sm">{t('Tanımlı bildirim kuralı yok.')}</p>
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {rules.map((rule) => (
              <li key={rule.id} className="flex flex-wrap items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{rule.name}</p>
                  <p className="muted-text text-sm">
                    {events.find((event) => event.key === rule.event_type)?.label ??
                      rule.event_type}{' '}
                    → {PROVIDERS[rule.provider] ?? rule.provider}
                  </p>
                </div>
                <Badge tone={rule.active ? 'success' : 'neutral'}>
                  {rule.active ? t('Etkin') : t('Kapalı')}
                </Badge>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    setEditing({
                      ...rule,
                      recipientText: (rule.recipients ?? []).join('\n'),
                    })
                  }
                >
                  {t('Düzenle')}</Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(rule.id)}
                  aria-label={t('{0} kuralını sil', { 0: rule.name })}
                >
                  <Trash2 className="size-4" />
                </Button>
              </li>
            ))}
          </ul>
        )}
      </CardBody>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Kuralı düzenle') : t('Yeni bildirim kuralı')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() => {
                if (!editing) return
                const { recipientText, ...rule } = editing
                save.mutate({
                  ...rule,
                  recipients: (recipientText ?? '')
                    .split('\n')
                    .map((line) => line.trim())
                    .filter(Boolean),
                })
              }}
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Kural adı')} htmlFor="nr-name" required>
              <Input
                id="nr-name"
                value={editing.name ?? ''}
                onChange={(event) => setEditing({ ...editing, name: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('Olay')} htmlFor="nr-event">
                <Select
                  id="nr-event"
                  value={editing.event_type ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, event_type: event.target.value })
                  }
                >
                  {events.map((event) => (
                    <option key={event.key} value={event.key}>
                      {event.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label={t('Kanal')} htmlFor="nr-provider">
                <Select
                  id="nr-provider"
                  value={editing.provider ?? 'email'}
                  onChange={(event) => setEditing({ ...editing, provider: event.target.value })}
                >
                  {Object.entries(PROVIDERS).map(([key, label]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
            {editing.provider && channelState(editing.provider) !== 'ready' && (
              <p className="rounded-lg bg-[var(--warning-bg)] px-3 py-2 text-sm text-[var(--warning)]">
                {channelState(editing.provider) === 'unconfigured'
                  ? t('Bu kanalın modülü henüz yapılandırılmamış. Modüller → Bildirimler sayfasından kurun; kural o ayarlarla gönderir.')
                  : t('Bu kanalın modülü kapalı; açılana kadar kural sessiz kalır.')}
              </p>
            )}
            <Field
              label={t('Alıcılar')}
              htmlFor="nr-recipients"
              hint={
                editing.provider === 'email'
                  ? t('Her satıra bir e-posta adresi. Boş bırakılırsa tüm aktif personele gider.')
                  : editing.provider === 'twilio' || editing.provider === 'netgsm'
                    ? t('Her satıra bir telefon numarası (+90… biçiminde).')
                    : t('Kanal ve kimlik bilgileri Modüller → Bildirimler sayfasındaki modül ayarlarından alınır.')
              }
            >
              <Textarea
                id="nr-recipients"
                rows={3}
                value={editing.recipientText ?? ''}
                onChange={(event) =>
                  setEditing({ ...editing, recipientText: event.target.value })
                }
              />
            </Field>
            <Checkbox
              label={t('Kural etkin')}
              checked={editing.active ?? true}
              onChange={(event) => setEditing({ ...editing, active: event.target.checked })}
            />
          </div>
        )}
      </Modal>
    </>
  )
}

/* ------------------------------------------------------------------ */
/* API credentials                                                     */
/* ------------------------------------------------------------------ */

interface APICredential {
  id: number
  name: string
  identifier: string
  permissions: string[] | null
  allowed_ips: string[] | null
  last_used_at: string | null
  expires_at: string | null
  revoked: boolean
}

export function APICredentialsPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [creating, setCreating] = useState(false)
  const [form, setForm] = useState({ name: '', allowed_ips: '', expires_at: '' })
  const [secret, setSecret] = useState<{ identifier: string; secret: string } | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'api-credentials'],
    queryFn: () => fetchData<APICredential[]>('/admin/api-credentials', { per_page: 100 }),
  })

  const permissions = useQuery({
    queryKey: ['admin', 'roles'],
    queryFn: () =>
      fetchData<{ permissions: { key: string; group: string; label: string }[] }>(
        '/admin/roles',
      ),
  })

  const [chosen, setChosen] = useState<string[]>([])

  const create = useMutation({
    mutationFn: () =>
      api.post<{ credential: APICredential; secret: string }>('/admin/api-credentials', {
        name: form.name,
        permissions: chosen,
        allowed_ips: form.allowed_ips
          .split('\n')
          .map((line) => line.trim())
          .filter(Boolean),
        expires_at: form.expires_at ? `${form.expires_at}T00:00:00Z` : null,
      }),
    onSuccess: ({ data: result }) => {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'api-credentials'] })
      setCreating(false)
      setForm({ name: '', allowed_ips: '', expires_at: '' })
      setChosen([])
      setSecret({ identifier: result.credential.identifier, secret: result.secret })
    },
    onError: (error) =>
      toast.error(t('Oluşturulamadı'), error instanceof ApiError ? error.message : ''),
  })

  const revoke = useMutation({
    mutationFn: (id: number) => api.delete(`/admin/api-credentials/${id}`),
    onSuccess: () => {
      toast.success(t('Anahtar iptal edildi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'api-credentials'] })
    },
  })

  async function copySecret() {
    if (!secret) return
    try {
      await navigator.clipboard.writeText(secret.secret)
      toast.success(t('Panoya kopyalandı'))
    } catch {
      toast.error(t('Kopyalanamadı'), t('Metni elle seçip kopyalayın.'))
    }
  }

  if (isLoading) return <LoadingBlock />

  const rows = data ?? []
  const catalogue = permissions.data?.permissions ?? []

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">{t('API kimlik bilgileri')}</h3>
            <p className="muted-text text-sm">
              {t('Dış sistemlerin API\'yi kullanması için makine anahtarları.')}</p>
          </div>
          <Button size="sm" onClick={() => setCreating(true)}>
            <Plus className="size-4" /> {t('Anahtar oluştur')}</Button>
        </div>

        {rows.length === 0 ? (
          <EmptyState
            icon={<KeyRound className="size-6" />}
            title={t('API anahtarı yok')}
            description={t('Entegrasyonlar için sınırlı yetkili anahtar üretin.')}
          />
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {rows.map((credential) => (
              <li key={credential.id} className="flex flex-wrap items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{credential.name}</p>
                  <p className="muted-text font-mono text-xs">{credential.identifier}</p>
                  <p className="muted-text text-xs">
                    {t('Son kullanım:')}{' '}{dateTime(credential.last_used_at)}
                    {credential.expires_at && t(' · Bitiş: {0}', { 0: dateTime(credential.expires_at) })}
                  </p>
                </div>
                <Badge tone={credential.revoked ? 'danger' : 'success'}>
                  {credential.revoked ? t('İptal') : t('Etkin')}
                </Badge>
                {!credential.revoked && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => revoke.mutate(credential.id)}
                    aria-label={t('{0} anahtarını iptal et', { 0: credential.name })}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </CardBody>

      <Modal
        open={creating}
        onClose={() => setCreating(false)}
        title={t('API anahtarı oluştur')}
        size="lg"
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setCreating(false)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={create.isPending}
              disabled={!form.name || chosen.length === 0}
              onClick={() => create.mutate()}
            >
              {t('Oluştur')}</Button>
          </div>
        }
      >
        <div className="space-y-4">
          <Field label={t('Anahtar adı')} htmlFor="ak-name" required>
            <Input
              id="ak-name"
              value={form.name}
              onChange={(event) => setForm({ ...form, name: event.target.value })}
              placeholder={t('Örn. Muhasebe entegrasyonu')}
            />
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              label={t('İzin verilen IP\'ler')}
              htmlFor="ak-ips"
              hint={t('Her satıra bir adres. Boşsa her yerden erişilir.')}
            >
              <Textarea
                id="ak-ips"
                rows={3}
                value={form.allowed_ips}
                onChange={(event) => setForm({ ...form, allowed_ips: event.target.value })}
              />
            </Field>
            <Field label={t('Son geçerlilik')} htmlFor="ak-exp">
              <Input
                id="ak-exp"
                type="date"
                value={form.expires_at}
                onChange={(event) => setForm({ ...form, expires_at: event.target.value })}
              />
            </Field>
          </div>

          <fieldset>
            <legend className="data-label mb-2">
              {t('İzinler (')}{chosen.length} {t('seçili) — en az bir tane gerekir')}</legend>
            <div className="max-h-64 space-y-1 overflow-y-auto rounded-lg border border-[var(--border)] p-3">
              {catalogue.map((permission) => (
                <Checkbox
                  key={permission.key}
                  label={`${permission.group} · ${permission.label}`}
                  checked={chosen.includes(permission.key)}
                  onChange={(event) =>
                    setChosen((current) =>
                      event.target.checked
                        ? [...current, permission.key]
                        : current.filter((key) => key !== permission.key),
                    )
                  }
                />
              ))}
            </div>
          </fieldset>
        </div>
      </Modal>

      <Modal
        open={!!secret}
        onClose={() => setSecret(null)}
        title={t('Anahtar oluşturuldu')}
        description={t('Gizli anahtar bir daha gösterilmez. Şimdi kaydedin.')}
        footer={
          <Button onClick={() => setSecret(null)}>{t('Kaydettim, kapat')}</Button>
        }
      >
        {secret && (
          <div className="space-y-4">
            <Field label={t('Kimlik (identifier)')} htmlFor="ak-id">
              <Input id="ak-id" readOnly value={secret.identifier} className="font-mono" />
            </Field>
            <Field label={t('Gizli anahtar (secret)')} htmlFor="ak-secret">
              <div className="flex gap-2">
                <Input id="ak-secret" readOnly value={secret.secret} className="font-mono" />
                <Button variant="secondary" onClick={copySecret} aria-label={t('Anahtarı kopyala')}>
                  <Copy className="size-4" />
                </Button>
              </div>
            </Field>
            <p className="muted-text text-sm">
              {t('İstekleri {0} ve {1} başlıklarıyla ya da {2} ile gönderin.', {
                0: 'X-API-Identifier',
                1: 'X-API-Secret',
                2: 'Authorization: Basic base64(identifier:secret)',
              })}
            </p>
          </div>
        )}
      </Modal>
    </>
  )
}
