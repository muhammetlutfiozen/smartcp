import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Save, Mail, Users, ShieldCheck, Plus, Eye } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { useAuth } from '@/hooks/useAuth'
import {
  Badge, Button, Card, CardBody, Checkbox, Field, Input, LoadingBlock,
  Modal, Select, Tabs, Textarea, useToast,
} from '@/components/ui'
import {
  APICredentialsPanel, CustomFieldsPanel, NotificationRulesPanel,
} from './SettingsPanels'

type SettingGroups = Record<string, Record<string, string>>

const GROUP_LABELS: Record<string, string> = {
  general: 'Genel',
  billing: 'Faturalama',
  automation: 'Otomasyon',
  orders: 'Siparişler',
  support: 'Destek',
  affiliate: 'Ortaklık',
  client: 'Müşteri Alanı',
  domains: 'Alan Adları',
}

const FIELD_LABELS: Record<string, string> = {
  company_name: 'Şirket adı',
  company_address: 'Şirket adresi',
  company_tax_id: 'Vergi numarası',
  support_email: 'Destek e-postası',
  logo_url: 'Logo adresi',
  default_currency: 'Varsayılan para birimi',
  invoice_prefix: 'Fatura numara öneki',
  invoice_start_number: 'Başlangıç fatura numarası',
  invoice_generation_days: 'Fatura kesme süresi (gün önce)',
  invoice_due_days: 'Ödeme vadesi (gün)',
  late_fee_type: 'Gecikme bedeli tipi',
  late_fee_amount: 'Gecikme bedeli',
  late_fee_min_days: 'Gecikme bedeli için asgari gün',
  tax_enabled: 'Vergi hesaplaması aktif',
  tax_type: 'Vergi tipi (dahil/hariç)',
  tax_compound: 'Bileşik vergi',
  suspend_days: 'Askıya alma süresi (gün)',
  suspend_warning_days: 'Askı uyarısı (gün önce)',
  terminate_days: 'Sonlandırma süresi (gün)',
  auto_unsuspend: 'Ödeme sonrası otomatik aktifleştir',
  domain_sync: 'Alan adı senkronizasyonu',
  cc_process_days: 'Otomatik tahsilat (gün önce)',
  cc_retry_days: 'Tekrar deneme günleri',
  auto_accept: 'Siparişleri otomatik onayla',
  fraud_module: 'Dolandırıcılık modülü',
  ticket_prefix: 'Talep numara öneki',
  auto_close_days: 'Talep otomatik kapatma (gün)',
  enabled: 'Program aktif',
  commission_percent: 'Komisyon oranı (%)',
  minimum_payout: 'Asgari ödeme tutarı',
  delay_days: 'Komisyon bekleme süresi (gün)',
  registration_open: 'Yeni kayıtlara açık',
  require_email_verification: 'E-posta doğrulaması zorunlu',
  tos_url: 'Kullanım şartları adresi',
}

const BOOLEAN_KEYS = new Set([
  'tax_enabled', 'tax_compound', 'auto_unsuspend', 'domain_sync', 'auto_accept',
  'enabled', 'registration_open', 'require_email_verification',
])

export default function AdminSettings() {
  const [tab, setTab] = useState('genel')

  return (
    <>
      <PageHeader title="Ayarlar" description="Sistem genelindeki yapılandırma." />
      <Card>
        <Tabs
          tabs={[
            { id: 'genel', label: 'Sistem ayarları' },
            { id: 'eposta', label: 'E-posta şablonları' },
            { id: 'bildirim', label: 'Bildirim kuralları' },
            { id: 'alanlar', label: 'Özel alanlar' },
            { id: 'personel', label: 'Personel ve roller' },
            { id: 'api', label: 'API anahtarları' },
            { id: 'vergi', label: 'Para birimi ve vergi' },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'genel' && <SystemSettings />}
        {tab === 'eposta' && <EmailTemplates />}
        {tab === 'bildirim' && <NotificationRulesPanel />}
        {tab === 'alanlar' && <CustomFieldsPanel />}
        {tab === 'personel' && <StaffPanel />}
        {tab === 'api' && <APICredentialsPanel />}
        {tab === 'vergi' && <CurrencyTaxPanel />}
      </Card>
    </>
  )
}

function SystemSettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const [values, setValues] = useState<Record<string, string>>({})

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'settings'],
    queryFn: () => fetchData<SettingGroups>('/admin/settings'),
  })

  const save = useMutation({
    mutationFn: () => api.put('/admin/settings', values),
    onSuccess: () => {
      toast.success('Ayarlar kaydedildi')
      setValues({})
      void queryClient.invalidateQueries({ queryKey: ['admin', 'settings'] })
    },
    onError: (error) =>
      toast.error('Kaydedilemedi', error instanceof ApiError ? error.message : ''),
  })

  if (isLoading || !data) return <LoadingBlock rows={8} />

  const value = (group: string, key: string) =>
    values[`${group}.${key}`] ?? data[group]?.[key] ?? ''

  const set = (group: string, key: string, next: string) =>
    setValues((current) => ({ ...current, [`${group}.${key}`]: next }))

  return (
    <CardBody className="space-y-8">
      {Object.entries(data)
        .sort(([a], [b]) => (GROUP_LABELS[a] ?? a).localeCompare(GROUP_LABELS[b] ?? b, 'tr'))
        .map(([group, entries]) => (
          <section key={group}>
            <h3 className="mb-3 text-sm font-semibold">{GROUP_LABELS[group] ?? group}</h3>
            <div className="grid gap-4 sm:grid-cols-2">
              {Object.keys(entries)
                .sort()
                .map((key) => {
                  const id = `setting-${group}-${key}`
                  const label = FIELD_LABELS[key] ?? key

                  if (BOOLEAN_KEYS.has(key)) {
                    return (
                      <Checkbox
                        key={key}
                        label={label}
                        checked={value(group, key) === 'true'}
                        disabled={!can('settings.manage')}
                        onChange={(event) =>
                          set(group, key, event.target.checked ? 'true' : 'false')
                        }
                      />
                    )
                  }
                  return (
                    <Field key={key} label={label} htmlFor={id}>
                      <Input
                        id={id}
                        value={value(group, key)}
                        disabled={!can('settings.manage')}
                        onChange={(event) => set(group, key, event.target.value)}
                      />
                    </Field>
                  )
                })}
            </div>
          </section>
        ))}

      {can('settings.manage') && (
        <div className="flex justify-end border-t border-[var(--border)] pt-5">
          <Button
            onClick={() => save.mutate()}
            loading={save.isPending}
            disabled={Object.keys(values).length === 0}
          >
            <Save className="size-4" />
            Değişiklikleri kaydet
          </Button>
        </div>
      )}
    </CardBody>
  )
}

interface EmailTemplate {
  id: number
  type: string
  name: string
  slug: string
  subject: string
  body: string
  disabled: boolean
}

function EmailTemplates() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<EmailTemplate | null>(null)
  const [testTo, setTestTo] = useState('')
  const [previewed, setPreviewed] = useState<{ subject: string; body: string } | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'email-templates'],
    queryFn: async () => {
      const envelope = await api.get<EmailTemplate[]>('/admin/email-templates', { per_page: 100 })
      return envelope.data
    },
  })

  const save = useMutation({
    mutationFn: () => api.post('/admin/email-templates', editing),
    onSuccess: () => {
      toast.success('Şablon kaydedildi')
      setEditing(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'email-templates'] })
    },
  })

  const testSMTP = useMutation({
    mutationFn: () => api.post('/admin/email-templates/test-smtp', { to: testTo }),
    onSuccess: () => toast.success('Test e-postası gönderildi'),
    onError: (error) =>
      toast.error('Gönderilemedi', error instanceof ApiError ? error.message : ''),
  })

  // The preview renders the template server-side with sample values, so the
  // operator sees exactly what a customer would receive.
  const preview = useMutation({
    mutationFn: () =>
      api.post<{ subject: string; body: string }>('/admin/email-templates/preview', {
        subject: editing?.subject ?? '',
        body: editing?.body ?? '',
      }),
    onSuccess: ({ data }) => setPreviewed(data),
    onError: (error) =>
      toast.error('Önizleme oluşturulamadı', error instanceof ApiError ? error.message : ''),
  })

  if (isLoading) return <LoadingBlock rows={6} />

  const grouped = (data ?? []).reduce<Record<string, EmailTemplate[]>>((acc, template) => {
    acc[template.type] = acc[template.type] ?? []
    acc[template.type].push(template)
    return acc
  }, {})

  return (
    <>
      <CardBody className="space-y-6">
        <div className="flex flex-wrap items-end gap-3 rounded-lg border border-[var(--border)] p-4">
          <div className="min-w-[16rem] flex-1">
            <Field label="SMTP testi" htmlFor="smtp-test" hint="Belirtilen adrese örnek bir e-posta gönderilir.">
              <Input
                id="smtp-test"
                type="email"
                value={testTo}
                placeholder="siz@ornek.com"
                onChange={(event) => setTestTo(event.target.value)}
              />
            </Field>
          </div>
          <Button variant="outline" onClick={() => testSMTP.mutate()} loading={testSMTP.isPending}>
            <Mail className="size-4" />
            Test gönder
          </Button>
        </div>

        {Object.entries(grouped).map(([type, templates]) => (
          <section key={type}>
            <h3 className="data-label mb-2">{type}</h3>
            <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
              {templates.map((template) => (
                <li key={template.id} className="flex items-center gap-3 px-4 py-2.5">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium">{template.name}</p>
                    <p className="muted-text truncate text-xs">{template.subject}</p>
                  </div>
                  {template.disabled && <Badge tone="neutral">Kapalı</Badge>}
                  <Button variant="ghost" size="sm" onClick={() => setEditing(template)}>
                    Düzenle
                  </Button>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </CardBody>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.name ?? ''}
        description="Değişkenler {{.client_name}} biçiminde kullanılır."
        size="xl"
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditing(null)}>
              Vazgeç
            </Button>
            <Button
              variant="secondary"
              onClick={() => preview.mutate()}
              loading={preview.isPending}
            >
              <Eye className="size-4" />
              Önizle
            </Button>
            <Button onClick={() => save.mutate()} loading={save.isPending}>
              Kaydet
            </Button>
          </>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label="Konu" htmlFor="tpl-subject" required>
              <Input
                id="tpl-subject"
                value={editing.subject}
                onChange={(event) => setEditing({ ...editing, subject: event.target.value })}
              />
            </Field>
            <Field label="İçerik (HTML)" htmlFor="tpl-body" required>
              <Textarea
                id="tpl-body"
                rows={16}
                className="font-mono text-xs"
                value={editing.body}
                onChange={(event) => setEditing({ ...editing, body: event.target.value })}
              />
            </Field>
            <Checkbox
              label="Şablonu devre dışı bırak"
              description="Bu bildirim gönderilmez."
              checked={editing.disabled}
              onChange={(event) => setEditing({ ...editing, disabled: event.target.checked })}
            />
          </div>
        )}
      </Modal>

      <Modal
        open={!!previewed}
        onClose={() => setPreviewed(null)}
        title="Şablon önizlemesi"
        description={previewed?.subject}
        size="xl"
      >
        {previewed && (
          <iframe
            title="E-posta önizlemesi"
            srcDoc={previewed.body}
            sandbox=""
            className="h-[60vh] w-full rounded-lg border border-[var(--border)] bg-white"
          />
        )}
      </Modal>
    </>
  )
}

interface Staff {
  id: number
  username: string
  email: string
  first_name: string
  last_name: string
  active: boolean
  role_id: number
  role?: { name: string }
}

interface Role {
  id: number
  name: string
  description: string
  is_super: boolean
  permissions: string[]
}

function StaffPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const [editing, setEditing] = useState<Partial<Staff> & { password?: string } | null>(null)

  const { data: staff } = useQuery({
    queryKey: ['admin', 'staff'],
    queryFn: async () => {
      const envelope = await api.get<Staff[]>('/admin/staff', { per_page: 100 })
      return envelope.data
    },
  })

  const { data: roles } = useQuery({
    queryKey: ['admin', 'roles'],
    queryFn: () =>
      fetchData<{ roles: Role[]; permissions: { key: string; group: string; label: string }[] }>(
        '/admin/roles',
      ),
  })

  const save = useMutation({
    mutationFn: () => api.post('/admin/staff', editing),
    onSuccess: () => {
      toast.success('Personel kaydedildi')
      setEditing(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'staff'] })
    },
    onError: (error) =>
      toast.error('Kaydedilemedi', error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      <CardBody className="space-y-6">
        <section>
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-semibold">Personel</h3>
            {can('staff.manage') && (
              <Button size="sm" onClick={() => setEditing({ active: true })}>
                <Plus className="size-4" />
                Personel ekle
              </Button>
            )}
          </div>
          <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
            {staff?.map((member) => (
              <li key={member.id} className="flex items-center gap-3 px-4 py-3">
                <Users className="muted-text size-4" />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">
                    {member.first_name} {member.last_name}
                  </p>
                  <p className="muted-text truncate text-xs">
                    {member.username} · {member.email}
                  </p>
                </div>
                <Badge tone={member.active ? 'success' : 'neutral'}>
                  {member.role?.name ?? '—'}
                </Badge>
                {can('staff.manage') && (
                  <Button variant="ghost" size="sm" onClick={() => setEditing(member)}>
                    Düzenle
                  </Button>
                )}
              </li>
            ))}
          </ul>
        </section>

        <section>
          <h3 className="mb-3 text-sm font-semibold">Roller</h3>
          <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
            {roles?.roles.map((role) => (
              <li key={role.id} className="flex items-center gap-3 px-4 py-3">
                <ShieldCheck className="muted-text size-4" />
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium">{role.name}</p>
                  <p className="muted-text truncate text-xs">{role.description}</p>
                </div>
                <Badge tone={role.is_super ? 'brand' : 'neutral'}>
                  {role.is_super ? 'Tüm yetkiler' : `${role.permissions?.length ?? 0} yetki`}
                </Badge>
              </li>
            ))}
          </ul>
        </section>
      </CardBody>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? 'Personeli düzenle' : 'Yeni personel'}
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditing(null)}>
              Vazgeç
            </Button>
            <Button onClick={() => save.mutate()} loading={save.isPending}>
              Kaydet
            </Button>
          </>
        }
      >
        {editing && (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Ad" htmlFor="staff-first" required>
                <Input
                  id="staff-first"
                  value={editing.first_name ?? ''}
                  onChange={(event) => setEditing({ ...editing, first_name: event.target.value })}
                />
              </Field>
              <Field label="Soyad" htmlFor="staff-last" required>
                <Input
                  id="staff-last"
                  value={editing.last_name ?? ''}
                  onChange={(event) => setEditing({ ...editing, last_name: event.target.value })}
                />
              </Field>
            </div>
            <Field label="Kullanıcı adı" htmlFor="staff-username" required>
              <Input
                id="staff-username"
                autoComplete="off"
                value={editing.username ?? ''}
                onChange={(event) => setEditing({ ...editing, username: event.target.value })}
              />
            </Field>
            <Field label="E-posta" htmlFor="staff-email" required>
              <Input
                id="staff-email"
                type="email"
                value={editing.email ?? ''}
                onChange={(event) => setEditing({ ...editing, email: event.target.value })}
              />
            </Field>
            <Field
              label="Şifre"
              htmlFor="staff-password"
              required={!editing.id}
              hint={editing.id ? 'Boş bırakırsanız değişmez.' : undefined}
            >
              <Input
                id="staff-password"
                type="password"
                autoComplete="new-password"
                value={editing.password ?? ''}
                onChange={(event) => setEditing({ ...editing, password: event.target.value })}
              />
            </Field>
            <Field label="Rol" htmlFor="staff-role" required>
              <Select
                id="staff-role"
                value={String(editing.role_id ?? '')}
                onChange={(event) => setEditing({ ...editing, role_id: Number(event.target.value) })}
              >
                <option value="">Seçiniz…</option>
                {roles?.roles.map((role) => (
                  <option key={role.id} value={role.id}>
                    {role.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Checkbox
              label="Hesap aktif"
              checked={editing.active ?? true}
              onChange={(event) => setEditing({ ...editing, active: event.target.checked })}
            />
          </div>
        )}
      </Modal>
    </>
  )
}

interface Currency {
  id: number
  code: string
  prefix: string
  suffix: string
  rate: string
  is_default: boolean
  format: number
}

interface TaxRule {
  id: number
  name: string
  country: string
  state: string
  rate: string
  level: number
}

function CurrencyTaxPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()

  const { data: currencies } = useQuery({
    queryKey: ['admin', 'currencies'],
    queryFn: () => fetchData<Currency[]>('/admin/currencies'),
  })

  const { data: taxes } = useQuery({
    queryKey: ['admin', 'tax-rules'],
    queryFn: () => fetchData<TaxRule[]>('/admin/tax-rules'),
  })

  const updateRates = useMutation({
    mutationFn: () => api.post<{ updated: number }>('/admin/currencies/update-rates'),
    onSuccess: (result) => {
      toast.success(`${result.data.updated} para biriminin kuru güncellendi`)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'currencies'] })
    },
    onError: (error) =>
      toast.error('Kurlar güncellenemedi', error instanceof ApiError ? error.message : ''),
  })

  return (
    <CardBody className="space-y-8">
      <section>
        <div className="mb-3 flex items-center justify-between">
          <h3 className="text-sm font-semibold">Para birimleri</h3>
          <Button
            variant="outline"
            size="sm"
            loading={updateRates.isPending}
            onClick={() => updateRates.mutate()}
          >
            Kurları güncelle
          </Button>
        </div>
        <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
          {currencies?.map((currency) => (
            <li key={currency.id} className="flex items-center gap-3 px-4 py-3">
              <span className="w-14 font-mono text-sm font-medium">{currency.code}</span>
              <span className="muted-text flex-1 text-sm">
                {currency.prefix}
                {currency.suffix}
              </span>
              <span className="tabular text-sm">{Number(currency.rate).toFixed(4)}</span>
              {currency.is_default && <Badge tone="brand">Varsayılan</Badge>}
            </li>
          ))}
        </ul>
      </section>

      <section>
        <h3 className="mb-3 text-sm font-semibold">Vergi kuralları</h3>
        <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
          {taxes?.map((rule) => (
            <li key={rule.id} className="flex items-center gap-3 px-4 py-3">
              <span className="flex-1 text-sm font-medium">{rule.name}</span>
              <span className="muted-text text-sm">
                {rule.country || 'Tüm ülkeler'}
                {rule.state && ` / ${rule.state}`}
              </span>
              <span className="tabular text-sm font-medium">%{Number(rule.rate).toFixed(0)}</span>
              <Badge tone="neutral">Seviye {rule.level}</Badge>
            </li>
          ))}
          {taxes?.length === 0 && (
            <li className="muted-text px-4 py-6 text-center text-sm">Vergi kuralı yok.</li>
          )}
        </ul>
      </section>
    </CardBody>
  )
}
