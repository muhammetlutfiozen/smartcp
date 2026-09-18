import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Save, Mail, Users, ShieldCheck, Plus, Eye, Trash2 } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { BackupPanel, IPBanPanel, ListPanel, OrderStatusPanel, StoragePanel, TicketStatusPanel, TwoFactorPanel } from './ToolPages'
import { useAuth } from '@/hooks/useAuth'
import {
  Badge, Button, Card, CardBody, Checkbox, Field, Input, LoadingBlock,
  Modal, Select, Tabs, Textarea, useToast,
} from '@/components/ui'
import {
  APICredentialsPanel, CustomFieldsPanel, NotificationRulesPanel,
} from './SettingsPanels'
import { COUNTRIES } from '@/lib/countries'
import { t } from '@/i18n'

type SettingGroups = Record<string, Record<string, string>>

const GROUP_LABELS: Record<string, string> = {
  general: 'Genel',
  billing: 'Faturalama',
  automation: 'Otomasyon',
  orders: t('Siparişler'),
  support: 'Destek',
  affiliate: t('Ortaklık'),
  client: t('Müşteri Alanı'),
  domains: t('Alan Adları'),
}

const FIELD_LABELS: Record<string, string> = {
  company_name: t('Şirket adı'),
  company_address: t('Şirket adresi'),
  company_tax_id: t('Vergi numarası'),
  support_email: t('Destek e-postası'),
  logo_url: 'Logo adresi',
  default_currency: t('Varsayılan para birimi'),
  invoice_prefix: t('Fatura numara öneki'),
  invoice_start_number: t('Başlangıç fatura numarası'),
  invoice_generation_days: t('Fatura kesme süresi (gün önce)'),
  invoice_due_days: t('Ödeme vadesi (gün)'),
  late_fee_type: 'Gecikme bedeli tipi',
  late_fee_amount: 'Gecikme bedeli',
  late_fee_min_days: t('Gecikme bedeli için asgari gün'),
  tax_enabled: t('Vergi hesaplaması aktif'),
  tax_type: t('Vergi tipi (dahil/hariç)'),
  tax_compound: t('Bileşik vergi'),
  suspend_days: t('Askıya alma süresi (gün)'),
  suspend_warning_days: t('Askı uyarısı (gün önce)'),
  terminate_days: t('Sonlandırma süresi (gün)'),
  auto_unsuspend: t('Ödeme sonrası otomatik aktifleştir'),
  domain_sync: t('Alan adı senkronizasyonu'),
  cc_process_days: t('Otomatik tahsilat (gün önce)'),
  cc_retry_days: t('Tekrar deneme günleri'),
  auto_accept: t('Siparişleri otomatik onayla'),
  fraud_module: t('Dolandırıcılık modülü'),
  ticket_prefix: t('Talep numara öneki'),
  auto_close_days: t('Talep otomatik kapatma (gün)'),
  enabled: 'Program aktif',
  commission_percent: t('Komisyon oranı (%)'),
  minimum_payout: t('Asgari ödeme tutarı'),
  delay_days: t('Komisyon bekleme süresi (gün)'),
  registration_open: t('Yeni kayıtlara açık'),
  require_email_verification: t('E-posta doğrulaması zorunlu'),
  tos_url: t('Kullanım şartları adresi'),
}

const BOOLEAN_KEYS = new Set([
  'tax_enabled', 'tax_compound', 'auto_unsuspend', 'domain_sync', 'auto_accept',
  'enabled', 'registration_open', 'require_email_verification',
])

export default function AdminSettings() {
  const [tab, setTab] = useTabParam('general')

  return (
    <>
      <PageHeader title={t('Ayarlar')} description={t('Sistem genelindeki yapılandırma.')} />
      <Card>
        <Tabs
          tabs={[
            { id: 'general', label: t('Sistem ayarları') },
            { id: 'automation', label: t('Otomasyon') },
            { id: 'email', label: t('E-posta şablonları') },
            { id: 'notifications', label: t('Bildirim kuralları') },
            { id: 'fields', label: t('Özel alanlar') },
            { id: 'staff', label: t('Personel ve roller') },
            { id: 'two-factor', label: '2FA' },
            { id: 'api', label: t('API anahtarları') },
            { id: 'tax', label: t('Para birimi ve vergi') },
            { id: 'ticket-statuses', label: t('Talep durumları') },
            { id: 'order-statuses', label: t('Sipariş durumları') },
            { id: 'spam', label: t('Spam kontrolü') },
            { id: 'banned-emails', label: t('Yasaklı e-postalar') },
            { id: 'banned-ips', label: t('Yasaklı IP') },
            { id: 'security-questions', label: t('Güvenlik soruları') },
            { id: 'storage', label: t('Depolama') },
            { id: 'backup', label: t('Yedekleme') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'general' && <SystemSettings />}
        {tab === 'email' && <EmailTemplates />}
        {tab === 'notifications' && <NotificationRulesPanel />}
        {tab === 'fields' && <CustomFieldsPanel />}
        {tab === 'automation' && <SystemSettings only={['automation', 'billing', 'domains']} />}
        {tab === 'staff' && <StaffPanel />}
        {tab === 'two-factor' && <TwoFactorPanel />}
        {tab === 'ticket-statuses' && <TicketStatusPanel />}
        {tab === 'order-statuses' && <OrderStatusPanel />}
        {tab === 'spam' && <ListPanel kind="spam_filter" title={t('Spam Kontrolü')} description={t('Konu ya da mesajında bu ifadeler geçen destek talepleri reddedilir. Küçük/büyük harf ayrımı yapılmaz.')} valueLabel={t('İfade')} placeholder={t('ucuz viagra')} />}
        {tab === 'banned-emails' && <ListPanel kind="banned_email" title={t('Yasaklı E-postalar')} description={t('Bu adres ya da alan adlarıyla kayıt olunamaz ve misafir talebi açılamaz. Alan adı için @ olmadan yazın (ör. gecici-posta.com).')} valueLabel={t('E-posta veya alan adı')} placeholder="gecici-posta.com" />}
        {tab === 'banned-ips' && <IPBanPanel />}
        {tab === 'security-questions' && <ListPanel kind="security_question" title={t('Güvenlik Soruları')} description={t('Müşteriler profilinden birini seçip yanıtlar; parola sıfırlama e-postası gönderilmeden önce yanıt istenir.')} valueLabel={t('Soru')} placeholder={t('İlk evcil hayvanınızın adı?')} />}
        {tab === 'storage' && <StoragePanel />}
        {tab === 'backup' && <BackupPanel />}
        {tab === 'api' && <APICredentialsPanel />}
        {tab === 'tax' && <CurrencyTaxPanel />}
      </Card>
    </>
  )
}

function SystemSettings({ only }: { only?: string[] } = {}) {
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
      toast.success(t('Ayarlar kaydedildi'))
      setValues({})
      void queryClient.invalidateQueries({ queryKey: ['admin', 'settings'] })
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  if (isLoading || !data) return <LoadingBlock rows={8} />

  const value = (group: string, key: string) =>
    values[`${group}.${key}`] ?? data[group]?.[key] ?? ''

  const set = (group: string, key: string, next: string) =>
    setValues((current) => ({ ...current, [`${group}.${key}`]: next }))

  return (
    <CardBody className="space-y-8">
      {Object.entries(data)
        .filter(([group]) => !only || only.includes(group))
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
            {t('Değişiklikleri kaydet')}</Button>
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
      toast.success(t('Şablon kaydedildi'))
      setEditing(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'email-templates'] })
    },
  })

  const testSMTP = useMutation({
    mutationFn: () => api.post('/admin/email-templates/test-smtp', { to: testTo }),
    onSuccess: () => toast.success(t('Test e-postası gönderildi')),
    onError: (error) =>
      toast.error(t('Gönderilemedi'), error instanceof ApiError ? error.message : ''),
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
      toast.error(t('Önizleme oluşturulamadı'), error instanceof ApiError ? error.message : ''),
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
            <Field label={t('SMTP testi')} htmlFor="smtp-test" hint={t('Belirtilen adrese örnek bir e-posta gönderilir.')}>
              <Input
                id="smtp-test"
                type="email"
                value={testTo}
                placeholder={t('siz@ornek.com')}
                onChange={(event) => setTestTo(event.target.value)}
              />
            </Field>
          </div>
          <Button variant="outline" onClick={() => testSMTP.mutate()} loading={testSMTP.isPending}>
            <Mail className="size-4" />
            {t('Test gönder')}</Button>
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
                  {template.disabled && <Badge tone="neutral">{t('Kapalı')}</Badge>}
                  <Button variant="ghost" size="sm" onClick={() => setEditing(template)}>
                    {t('Düzenle')}</Button>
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
        description={t('Değişkenler {{.client_name}} biçiminde kullanılır.')}
        size="xl"
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              variant="secondary"
              onClick={() => preview.mutate()}
              loading={preview.isPending}
            >
              <Eye className="size-4" />
              {t('Önizle')}</Button>
            <Button onClick={() => save.mutate()} loading={save.isPending}>
              {t('Kaydet')}</Button>
          </>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Konu')} htmlFor="tpl-subject" required>
              <Input
                id="tpl-subject"
                value={editing.subject}
                onChange={(event) => setEditing({ ...editing, subject: event.target.value })}
              />
            </Field>
            <Field label={t('İçerik (HTML)')} htmlFor="tpl-body" required>
              <Textarea
                id="tpl-body"
                rows={16}
                className="font-mono text-xs"
                value={editing.body}
                onChange={(event) => setEditing({ ...editing, body: event.target.value })}
              />
            </Field>
            <Checkbox
              label={t('Şablonu devre dışı bırak')}
              description={t('Bu bildirim gönderilmez.')}
              checked={editing.disabled}
              onChange={(event) => setEditing({ ...editing, disabled: event.target.checked })}
            />
          </div>
        )}
      </Modal>

      <Modal
        open={!!previewed}
        onClose={() => setPreviewed(null)}
        title={t('Şablon önizlemesi')}
        description={previewed?.subject}
        size="xl"
      >
        {previewed && (
          <iframe
            title={t('E-posta önizlemesi')}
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
  const [editingRole, setEditingRole] = useState<Partial<Role> | null>(null)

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
      toast.success(t('Personel kaydedildi'))
      setEditing(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'staff'] })
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const removeStaff = useMutation({
    mutationFn: (staffID: number) => api.delete(`/admin/staff/${staffID}`),
    onSuccess: () => {
      toast.success(t('Personel silindi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'staff'] })
    },
    onError: (error) =>
      toast.error(t('Silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  const saveRole = useMutation({
    mutationFn: () => api.post('/admin/roles', editingRole),
    onSuccess: () => {
      toast.success(t('Rol kaydedildi'))
      setEditingRole(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'roles'] })
    },
    onError: (error) =>
      toast.error(t('Rol kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const removeRole = useMutation({
    mutationFn: (roleID: number) => api.delete(`/admin/roles/${roleID}`),
    onSuccess: () => {
      toast.success(t('Rol silindi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'roles'] })
    },
    onError: (error) =>
      toast.error(t('Rol silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  function togglePermission(key: string) {
    setEditingRole((current) => {
      if (!current) return current
      const list = current.permissions ?? []
      return {
        ...current,
        permissions: list.includes(key)
          ? list.filter((item) => item !== key)
          : [...list, key],
      }
    })
  }

  return (
    <>
      <CardBody className="space-y-6">
        <section>
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-semibold">{t('Personel')}</h3>
            {can('staff.manage') && (
              <Button size="sm" onClick={() => setEditing({ active: true })}>
                <Plus className="size-4" />
                {t('Personel ekle')}</Button>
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
                  <>
                    <Button variant="ghost" size="sm" onClick={() => setEditing(member)}>
                      {t('Düzenle')}</Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => removeStaff.mutate(member.id)}
                      aria-label={t('{0} hesabını sil', { 0: member.username })}
                    >
                      <Trash2 className="size-4" />
                    </Button>
                  </>
                )}
              </li>
            ))}
          </ul>
        </section>

        <section>
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-semibold">{t('Roller')}</h3>
            {can('staff.manage') && (
              <Button
                size="sm"
                onClick={() =>
                  setEditingRole({ name: '', description: '', permissions: [], is_super: false })
                }
              >
                <Plus className="size-4" />
                {t('Rol ekle')}</Button>
            )}
          </div>
          <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
            {roles?.roles.map((role) => (
              <li key={role.id} className="flex items-center gap-3 px-4 py-3">
                <ShieldCheck className="muted-text size-4" />
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium">{role.name}</p>
                  <p className="muted-text truncate text-xs">{role.description}</p>
                </div>
                <Badge tone={role.is_super ? 'brand' : 'neutral'}>
                  {role.is_super ? t('Tüm yetkiler') : `${role.permissions?.length ?? 0} yetki`}
                </Badge>
                {can('staff.manage') && (
                  <>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setEditingRole({ ...role, permissions: role.permissions ?? [] })}
                    >
                      {t('Düzenle')}</Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => removeRole.mutate(role.id)}
                      aria-label={t('{0} rolünü sil', { 0: role.name })}
                    >
                      <Trash2 className="size-4" />
                    </Button>
                  </>
                )}
              </li>
            ))}
          </ul>
        </section>
      </CardBody>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Personeli düzenle') : t('Yeni personel')}
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button onClick={() => save.mutate()} loading={save.isPending}>
              {t('Kaydet')}</Button>
          </>
        }
      >
        {editing && (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('Ad')} htmlFor="staff-first" required>
                <Input
                  id="staff-first"
                  value={editing.first_name ?? ''}
                  onChange={(event) => setEditing({ ...editing, first_name: event.target.value })}
                />
              </Field>
              <Field label={t('Soyad')} htmlFor="staff-last" required>
                <Input
                  id="staff-last"
                  value={editing.last_name ?? ''}
                  onChange={(event) => setEditing({ ...editing, last_name: event.target.value })}
                />
              </Field>
            </div>
            <Field label={t('Kullanıcı adı')} htmlFor="staff-username" required>
              <Input
                id="staff-username"
                autoComplete="off"
                value={editing.username ?? ''}
                onChange={(event) => setEditing({ ...editing, username: event.target.value })}
              />
            </Field>
            <Field label={t('E-posta')} htmlFor="staff-email" required>
              <Input
                id="staff-email"
                type="email"
                value={editing.email ?? ''}
                onChange={(event) => setEditing({ ...editing, email: event.target.value })}
              />
            </Field>
            <Field
              label={t('Şifre')}
              htmlFor="staff-password"
              required={!editing.id}
              hint={editing.id ? t('Boş bırakırsanız değişmez.') : undefined}
            >
              <Input
                id="staff-password"
                type="password"
                autoComplete="new-password"
                value={editing.password ?? ''}
                onChange={(event) => setEditing({ ...editing, password: event.target.value })}
              />
            </Field>
            <Field label={t('Rol')} htmlFor="staff-role" required>
              <Select
                id="staff-role"
                value={String(editing.role_id ?? '')}
                onChange={(event) => setEditing({ ...editing, role_id: Number(event.target.value) })}
              >
                <option value="">{t('Seçiniz…')}</option>
                {roles?.roles.map((role) => (
                  <option key={role.id} value={role.id}>
                    {role.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Checkbox
              label={t('Hesap aktif')}
              checked={editing.active ?? true}
              onChange={(event) => setEditing({ ...editing, active: event.target.checked })}
            />
          </div>
        )}
      </Modal>
      <Modal
        open={!!editingRole}
        onClose={() => setEditingRole(null)}
        title={editingRole?.id ? t('Rolü düzenle') : t('Yeni rol')}
        size="lg"
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditingRole(null)}>
              {t('Vazgeç')}</Button>
            <Button onClick={() => saveRole.mutate()} loading={saveRole.isPending}>
              {t('Kaydet')}</Button>
          </>
        }
      >
        {editingRole && (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('Rol adı')} htmlFor="role-name" required>
                <Input
                  id="role-name"
                  value={editingRole.name ?? ''}
                  onChange={(event) =>
                    setEditingRole({ ...editingRole, name: event.target.value })
                  }
                />
              </Field>
              <Field label={t('Açıklama')} htmlFor="role-desc">
                <Input
                  id="role-desc"
                  value={editingRole.description ?? ''}
                  onChange={(event) =>
                    setEditingRole({ ...editingRole, description: event.target.value })
                  }
                />
              </Field>
            </div>

            <Checkbox
              label={t('Süper yönetici')}
              description={t('Tüm izinlere sahip olur; aşağıdaki seçim yok sayılır.')}
              checked={editingRole.is_super ?? false}
              onChange={(event) =>
                setEditingRole({ ...editingRole, is_super: event.target.checked })
              }
            />

            {!editingRole.is_super && (
              <fieldset>
                <legend className="data-label mb-2">
                  {t('İzinler (')}{(editingRole.permissions ?? []).length} {t('seçili)')}</legend>
                <div className="max-h-72 space-y-4 overflow-y-auto rounded-lg border border-[var(--border)] p-3">
                  {Object.entries(
                    (roles?.permissions ?? []).reduce<
                      Record<string, { key: string; group: string; label: string }[]>
                    >((acc, permission) => {
                      acc[permission.group] = acc[permission.group] ?? []
                      acc[permission.group].push(permission)
                      return acc
                    }, {}),
                  ).map(([group, entries]) => (
                    <div key={group}>
                      <p className="mb-1 text-xs font-semibold">{group}</p>
                      <div className="grid gap-1 sm:grid-cols-2">
                        {entries.map((permission) => (
                          <Checkbox
                            key={permission.key}
                            label={permission.label}
                            checked={(editingRole.permissions ?? []).includes(permission.key)}
                            onChange={() => togglePermission(permission.key)}
                          />
                        ))}
                      </div>
                    </div>
                  ))}
                </div>
              </fieldset>
            )}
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
  const [editingCurrency, setEditingCurrency] = useState<Partial<Currency> | null>(null)
  const [editingTax, setEditingTax] = useState<Partial<TaxRule> | null>(null)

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
      toast.success(t('{0} para biriminin kuru güncellendi', { 0: result.data.updated }))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'currencies'] })
    },
    onError: (error) =>
      toast.error(t('Kurlar güncellenemedi'), error instanceof ApiError ? error.message : ''),
  })

  const saveCurrency = useMutation({
    mutationFn: () => api.post('/admin/currencies', editingCurrency),
    onSuccess: () => {
      toast.success(t('Para birimi kaydedildi'))
      setEditingCurrency(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'currencies'] })
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const removeCurrency = useMutation({
    mutationFn: (currencyID: number) => api.delete(`/admin/currencies/${currencyID}`),
    onSuccess: () => {
      toast.success(t('Para birimi silindi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'currencies'] })
    },
    onError: (error) =>
      toast.error(t('Silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  const saveTax = useMutation({
    mutationFn: () => api.post('/admin/tax-rules', editingTax),
    onSuccess: () => {
      toast.success(t('Vergi kuralı kaydedildi'))
      setEditingTax(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'tax-rules'] })
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const removeTax = useMutation({
    mutationFn: (ruleID: number) => api.delete(`/admin/tax-rules/${ruleID}`),
    onSuccess: () => {
      toast.success(t('Vergi kuralı silindi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'tax-rules'] })
    },
    onError: (error) =>
      toast.error(t('Silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      <CardBody className="space-y-8">
        <section>
          <div className="mb-3 flex items-center justify-between gap-2">
            <h3 className="text-sm font-semibold">{t('Para birimleri')}</h3>
            <div className="flex gap-2">
              <Button
                variant="outline"
                size="sm"
                loading={updateRates.isPending}
                onClick={() => updateRates.mutate()}
              >
                {t('Kurları güncelle')}</Button>
              <Button
                size="sm"
                onClick={() =>
                  setEditingCurrency({ code: '', prefix: '', suffix: '', rate: '1', format: 2 })
                }
              >
                <Plus className="size-4" />
                {t('Ekle')}</Button>
            </div>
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
                {currency.is_default && <Badge tone="brand">{t('Varsayılan')}</Badge>}
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setEditingCurrency({ ...currency })}
                >
                  {t('Düzenle')}</Button>
                {!currency.is_default && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => removeCurrency.mutate(currency.id)}
                    aria-label={t('{0} para birimini sil', { 0: currency.code })}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                )}
              </li>
            ))}
          </ul>
        </section>

        <section>
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-semibold">{t('Vergi kuralları')}</h3>
            <Button
              size="sm"
              onClick={() =>
                setEditingTax({ name: 'KDV', country: 'TR', state: '', rate: '20', level: 1 })
              }
            >
              <Plus className="size-4" />
              {t('Kural ekle')}</Button>
          </div>
          <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
            {taxes?.map((rule) => (
              <li key={rule.id} className="flex items-center gap-3 px-4 py-3">
                <span className="flex-1 text-sm font-medium">{rule.name}</span>
                <span className="muted-text text-sm">
                  {rule.country || t('Tüm ülkeler')}
                  {rule.state && ` / ${rule.state}`}
                </span>
                <span className="tabular text-sm font-medium">
                  %{Number(rule.rate).toFixed(0)}
                </span>
                <Badge tone="neutral">{t('Seviye')}{' '}{rule.level}</Badge>
                <Button variant="ghost" size="sm" onClick={() => setEditingTax({ ...rule })}>
                  {t('Düzenle')}</Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => removeTax.mutate(rule.id)}
                  aria-label={t('{0} kuralını sil', { 0: rule.name })}
                >
                  <Trash2 className="size-4" />
                </Button>
              </li>
            ))}
            {taxes?.length === 0 && (
              <li className="muted-text px-4 py-6 text-center text-sm">{t('Vergi kuralı yok.')}</li>
            )}
          </ul>
        </section>
      </CardBody>

      <Modal
        open={!!editingCurrency}
        onClose={() => setEditingCurrency(null)}
        title={editingCurrency?.id ? t('Para birimini düzenle') : t('Yeni para birimi')}
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditingCurrency(null)}>
              {t('Vazgeç')}</Button>
            <Button onClick={() => saveCurrency.mutate()} loading={saveCurrency.isPending}>
              {t('Kaydet')}</Button>
          </>
        }
      >
        {editingCurrency && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t('Kod')} htmlFor="cur-code" required hint={t('ISO 4217, örn. USD')}>
              <Input
                id="cur-code"
                className="font-mono"
                maxLength={3}
                value={editingCurrency.code ?? ''}
                onChange={(event) =>
                  setEditingCurrency({
                    ...editingCurrency,
                    code: event.target.value.toUpperCase(),
                  })
                }
              />
            </Field>
            <Field label={t('Kur')} htmlFor="cur-rate" hint={t('Varsayılan para birimine göre')}>
              <Input
                id="cur-rate"
                value={editingCurrency.rate ?? '1'}
                onChange={(event) =>
                  setEditingCurrency({ ...editingCurrency, rate: event.target.value })
                }
              />
            </Field>
            <Field label={t('Ön ek')} htmlFor="cur-prefix" hint={t('Örn. $')}>
              <Input
                id="cur-prefix"
                value={editingCurrency.prefix ?? ''}
                onChange={(event) =>
                  setEditingCurrency({ ...editingCurrency, prefix: event.target.value })
                }
              />
            </Field>
            <Field label={t('Son ek')} htmlFor="cur-suffix" hint={t('Örn. TL')}>
              <Input
                id="cur-suffix"
                value={editingCurrency.suffix ?? ''}
                onChange={(event) =>
                  setEditingCurrency({ ...editingCurrency, suffix: event.target.value })
                }
              />
            </Field>
            <Field label={t('Biçim')} htmlFor="cur-format" className="sm:col-span-2">
              <Select
                id="cur-format"
                value={String(editingCurrency.format ?? 2)}
                onChange={(event) =>
                  setEditingCurrency({ ...editingCurrency, format: Number(event.target.value) })
                }
              >
                <option value="1">1,234.56</option>
                <option value="2">1.234,56</option>
                <option value="3">1 234,56</option>
              </Select>
            </Field>
          </div>
        )}
      </Modal>

      <Modal
        open={!!editingTax}
        onClose={() => setEditingTax(null)}
        title={editingTax?.id ? t('Vergi kuralını düzenle') : t('Yeni vergi kuralı')}
        description={t('Ülke ve şehir eşleşen en özel kural uygulanır.')}
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditingTax(null)}>
              {t('Vazgeç')}</Button>
            <Button onClick={() => saveTax.mutate()} loading={saveTax.isPending}>
              {t('Kaydet')}</Button>
          </>
        }
      >
        {editingTax && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t('Kural adı')} htmlFor="tax-name" required>
              <Input
                id="tax-name"
                value={editingTax.name ?? ''}
                onChange={(event) => setEditingTax({ ...editingTax, name: event.target.value })}
              />
            </Field>
            <Field label={t('Oran (%)')} htmlFor="tax-rate" required>
              <Input
                id="tax-rate"
                value={editingTax.rate ?? ''}
                onChange={(event) => setEditingTax({ ...editingTax, rate: event.target.value })}
              />
            </Field>
            <Field label={t('Ülke')} htmlFor="tax-country" hint={t('Boşsa tüm ülkeler')}>
              <Select
                id="tax-country"
                value={editingTax.country ?? ''}
                onChange={(event) =>
                  setEditingTax({ ...editingTax, country: event.target.value })
                }
              >
                <option value="">{t('Tüm ülkeler')}</option>
                {COUNTRIES.map((country) => (
                  <option key={country.code} value={country.code}>
                    {country.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t('Şehir / eyalet')} htmlFor="tax-state" hint={t('Boşsa tümü')}>
              <Input
                id="tax-state"
                value={editingTax.state ?? ''}
                onChange={(event) => setEditingTax({ ...editingTax, state: event.target.value })}
              />
            </Field>
            <Field
              label={t('Seviye')}
              htmlFor="tax-level"
              className="sm:col-span-2"
              hint={t('Seviye 2 kurallar seviye 1\'in üstüne bileşik uygulanabilir.')}
            >
              <Select
                id="tax-level"
                value={String(editingTax.level ?? 1)}
                onChange={(event) =>
                  setEditingTax({ ...editingTax, level: Number(event.target.value) })
                }
              >
                <option value="1">{t('Seviye 1')}</option>
                <option value="2">{t('Seviye 2')}</option>
              </Select>
            </Field>
          </div>
        )}
      </Modal>
    </>
  )
}
