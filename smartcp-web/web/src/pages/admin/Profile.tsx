import { useTabParam } from '@/hooks/useTabParam'
import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LogOut, Monitor, Save, ShieldCheck, ShieldOff } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  Checkbox,
  Field,
  Input,
  LoadingBlock,
  Modal,
  Select,
  Tabs,
  Textarea,
  useToast,
} from '@/components/ui'
import { ApiError, api, fetchData } from '@/lib/api'
import { dateTime } from '@/lib/format'
import { t, applyAccountLocale } from '@/i18n'

interface AdminProfile {
  admin: {
    id: number
    username: string
    email: string
    first_name: string
    last_name: string
    signature: string
    language: string
    timezone: string
    ticket_notifications: boolean
    two_factor_enabled: boolean
    last_login_at: string | null
    last_login_ip: string
    role?: { name: string }
  }
  permissions: string[]
}

interface Session {
  id: number
  ip_address: string
  user_agent: string
  expires_at: string
  created_at: string
}

interface TwoFactorSetup {
  secret: string
  qr_code: string
  recovery_codes: string[]
}

export default function AdminProfile() {
  const [tab, setTab] = useTabParam('profile')

  return (
    <>
      <PageHeader
        title={t('Profilim')}
        description={t('Kendi hesabınızın bilgileri, şifresi ve oturumları.')}
      />
      <Card>
        <Tabs
          tabs={[
            { id: 'profile', label: t('Profil') },
            { id: 'security', label: t('Güvenlik') },
            { id: 'sessions', label: t('Oturumlar') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'profile' && <ProfileForm />}
        {tab === 'security' && <SecurityPanel />}
        {tab === 'sessions' && <SessionsPanel />}
      </Card>
    </>
  )
}

function ProfileForm() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form, setForm] = useState<AdminProfile['admin'] | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'profile'],
    queryFn: () => fetchData<AdminProfile>('/admin/profile'),
  })

  useEffect(() => {
    if (data) setForm(data.admin)
  }, [data])

  const save = useMutation({
    mutationFn: () =>
      api.put('/admin/profile', {
        first_name: form?.first_name ?? '',
        last_name: form?.last_name ?? '',
        email: form?.email ?? '',
        signature: form?.signature ?? '',
        language: form?.language ?? 'tr',
        timezone: form?.timezone ?? '',
        ticket_notifications: form?.ticket_notifications ?? true,
      }),
    onSuccess: () => {
      toast.success(t('Profiliniz güncellendi'))
      applyAccountLocale(form?.language)
      queryClient.invalidateQueries({ queryKey: ['admin', 'profile'] })
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  if (isLoading || !form) return <LoadingBlock />

  const set =
    (key: keyof AdminProfile['admin']) =>
    (event: { target: { value: string } }) =>
      setForm({ ...form, [key]: event.target.value })

  return (
    <CardBody className="space-y-5">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-mono text-sm">{form.username}</span>
        {data?.admin.role?.name && <Badge tone="brand">{data.admin.role.name}</Badge>}
        {form.last_login_at && (
          <span className="muted-text text-sm">
            {t('Son giriş:')}{' '}{dateTime(form.last_login_at)} · {form.last_login_ip}
          </span>
        )}
      </div>

      <div className="grid max-w-2xl gap-4 sm:grid-cols-2">
        <Field label={t('Ad')} htmlFor="a-first" required>
          <Input id="a-first" value={form.first_name} onChange={set('first_name')} />
        </Field>
        <Field label={t('Soyad')} htmlFor="a-last" required>
          <Input id="a-last" value={form.last_name} onChange={set('last_name')} />
        </Field>
        <Field label={t('E-posta')} htmlFor="a-mail" required className="sm:col-span-2">
          <Input id="a-mail" type="email" value={form.email} onChange={set('email')} />
        </Field>
        <Field label={t('Dil')} htmlFor="a-lang">
          <Select id="a-lang" value={form.language} onChange={set('language')}>
            <option value="tr">{t('Türkçe')}</option>
            <option value="en">English</option>
          </Select>
        </Field>
        <Field label={t('Saat dilimi')} htmlFor="a-tz" hint={t('Örn. Europe/Istanbul')}>
          <Input id="a-tz" value={form.timezone} onChange={set('timezone')} />
        </Field>
        <Field
          label={t('Destek imzası')}
          htmlFor="a-sign"
          className="sm:col-span-2"
          hint={t('Yanıtlarınızın altına eklenir.')}
        >
          <Textarea id="a-sign" rows={3} value={form.signature} onChange={set('signature')} />
        </Field>
      </div>

      <Checkbox
        label={t('Yeni destek talebi ve yanıtlarında e-posta gönder')}
        checked={form.ticket_notifications}
        onChange={(event) => setForm({ ...form, ticket_notifications: event.target.checked })}
      />

      <div>
        <Button onClick={() => save.mutate()} loading={save.isPending}>
          <Save className="size-4" /> {t('Kaydet')}</Button>
      </div>
    </CardBody>
  )
}

function SecurityPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [passwords, setPasswords] = useState({ current: '', next: '', confirm: '' })
  const [setup, setSetup] = useState<TwoFactorSetup | null>(null)
  const [code, setCode] = useState('')
  const [disableOpen, setDisableOpen] = useState(false)
  const [disablePassword, setDisablePassword] = useState('')

  const { data } = useQuery({
    queryKey: ['admin', 'profile'],
    queryFn: () => fetchData<AdminProfile>('/admin/profile'),
  })
  const twoFactorOn = data?.admin.two_factor_enabled ?? false

  const changePassword = useMutation({
    mutationFn: () =>
      api.post('/admin/profile/password', {
        current_password: passwords.current,
        new_password: passwords.next,
        confirm_password: passwords.confirm,
      }),
    onSuccess: () => {
      toast.success(t('Şifreniz güncellendi'), t('Diğer oturumlarınız kapatıldı.'))
      setPasswords({ current: '', next: '', confirm: '' })
    },
    onError: (error) =>
      toast.error(t('Şifre değiştirilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const start2FA = useMutation({
    mutationFn: () => api.post<TwoFactorSetup>('/admin/profile/2fa/setup'),
    onSuccess: ({ data: result }) => setSetup(result),
    onError: (error) =>
      toast.error(t('Kurulum başlatılamadı'), error instanceof ApiError ? error.message : ''),
  })

  const confirm2FA = useMutation({
    mutationFn: () => api.post('/admin/profile/2fa/confirm', { code }),
    onSuccess: () => {
      toast.success(t('İki adımlı doğrulama etkinleştirildi'))
      queryClient.invalidateQueries({ queryKey: ['admin', 'profile'] })
      setSetup(null)
      setCode('')
    },
    onError: (error) =>
      toast.error(t('Kod doğrulanamadı'), error instanceof ApiError ? error.message : ''),
  })

  const disable2FA = useMutation({
    mutationFn: () => api.post('/admin/profile/2fa/disable', { password: disablePassword }),
    onSuccess: () => {
      toast.success(t('İki adımlı doğrulama kapatıldı'))
      queryClient.invalidateQueries({ queryKey: ['admin', 'profile'] })
      setDisableOpen(false)
      setDisablePassword('')
    },
    onError: (error) =>
      toast.error(t('Kapatılamadı'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      <CardBody className="space-y-8">
        <section className="space-y-4">
          <div>
            <h3 className="text-sm font-semibold">{t('Şifre değiştir')}</h3>
            <p className="muted-text text-sm">
              {t('Şifre değişikliği diğer tüm oturumlarınızı kapatır.')}</p>
          </div>
          <div className="grid max-w-lg gap-4">
            <Field label={t('Mevcut şifre')} htmlFor="ap-current" required>
              <Input
                id="ap-current"
                type="password"
                autoComplete="current-password"
                value={passwords.current}
                onChange={(event) => setPasswords({ ...passwords, current: event.target.value })}
              />
            </Field>
            <Field label={t('Yeni şifre')} htmlFor="ap-next" required hint={t('En az 8 karakter.')}>
              <Input
                id="ap-next"
                type="password"
                autoComplete="new-password"
                value={passwords.next}
                onChange={(event) => setPasswords({ ...passwords, next: event.target.value })}
              />
            </Field>
            <Field label={t('Yeni şifre (tekrar)')} htmlFor="ap-confirm" required>
              <Input
                id="ap-confirm"
                type="password"
                autoComplete="new-password"
                value={passwords.confirm}
                onChange={(event) => setPasswords({ ...passwords, confirm: event.target.value })}
              />
            </Field>
            <div>
              <Button
                onClick={() => changePassword.mutate()}
                loading={changePassword.isPending}
                disabled={!passwords.current || passwords.next.length < 8}
              >
                {t('Şifreyi güncelle')}</Button>
            </div>
          </div>
        </section>

        <section className="space-y-3 border-t border-[var(--border)] pt-6">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-sm font-semibold">{t('İki adımlı doğrulama')}</h3>
            <Badge tone={twoFactorOn ? 'success' : 'warning'}>
              {twoFactorOn ? t('Etkin') : t('Kapalı')}
            </Badge>
          </div>
          <p className="muted-text text-sm">
            {t('Yönetim hesapları için iki adımlı doğrulama şiddetle önerilir.')}</p>
          {twoFactorOn ? (
            <Button variant="danger" onClick={() => setDisableOpen(true)}>
              <ShieldOff className="size-4" /> {t('Kapat')}</Button>
          ) : (
            <Button
              variant="outline"
              onClick={() => start2FA.mutate()}
              loading={start2FA.isPending}
            >
              <ShieldCheck className="size-4" /> {t('Kur')}</Button>
          )}
        </section>
      </CardBody>

      <Modal
        open={!!setup}
        onClose={() => setSetup(null)}
        title={t('İki adımlı doğrulama kurulumu')}
        description={t('QR kodu doğrulama uygulamanızla tarayın.')}
        footer={
          <>
            <Button variant="ghost" onClick={() => setSetup(null)}>
              {t('Vazgeç')}</Button>
            <Button
              onClick={() => confirm2FA.mutate()}
              loading={confirm2FA.isPending}
              disabled={code.length < 6}
            >
              {t('Etkinleştir')}</Button>
          </>
        }
      >
        {setup && (
          <div className="space-y-5">
            <div className="flex justify-center">
              <img
                src={setup.qr_code}
                alt={t('İki adımlı doğrulama QR kodu')}
                className="size-48 rounded-lg border border-[var(--border)] bg-white p-2"
              />
            </div>
            <Field label={t('Manuel kurulum anahtarı')} htmlFor="ap-secret">
              <Input id="ap-secret" readOnly value={setup.secret} className="font-mono" />
            </Field>
            <div>
              <p className="data-label mb-2">{t('Kurtarma kodları')}</p>
              <p className="muted-text mb-2 text-xs">
                {t('Her kod yalnızca bir kez kullanılabilir. Güvenli bir yere kaydedin.')}</p>
              <div className="grid grid-cols-2 gap-1.5 rounded-lg bg-[var(--muted)] p-3 font-mono text-xs">
                {(setup.recovery_codes ?? []).map((recovery) => (
                  <span key={recovery}>{recovery}</span>
                ))}
              </div>
            </div>
            <Field label={t('Uygulamadaki 6 haneli kod')} htmlFor="ap-totp" required>
              <Input
                id="ap-totp"
                inputMode="numeric"
                maxLength={6}
                value={code}
                onChange={(event) => setCode(event.target.value)}
                className="text-center font-mono text-lg tracking-[0.4em]"
              />
            </Field>
          </div>
        )}
      </Modal>

      <Modal
        open={disableOpen}
        onClose={() => setDisableOpen(false)}
        title={t('İki adımlı doğrulamayı kapat')}
        description={t('Onaylamak için hesap şifrenizi girin.')}
        footer={
          <>
            <Button variant="ghost" onClick={() => setDisableOpen(false)}>
              {t('Vazgeç')}</Button>
            <Button
              variant="danger"
              loading={disable2FA.isPending}
              disabled={!disablePassword}
              onClick={() => disable2FA.mutate()}
            >
              {t('Kapat')}</Button>
          </>
        }
      >
        <Field label={t('Hesap şifresi')} htmlFor="ap-disable" required>
          <Input
            id="ap-disable"
            type="password"
            autoComplete="current-password"
            value={disablePassword}
            onChange={(event) => setDisablePassword(event.target.value)}
          />
        </Field>
      </Modal>
    </>
  )
}

function SessionsPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'sessions'],
    queryFn: () => fetchData<Session[]>('/admin/profile/sessions'),
  })

  const revoke = useMutation({
    mutationFn: () => api.delete('/admin/profile/sessions'),
    onSuccess: () => {
      toast.success(t('Tüm oturumlar kapatıldı'), t('Bu cihazda yeniden giriş yapmanız gerekebilir.'))
      queryClient.invalidateQueries({ queryKey: ['admin', 'sessions'] })
    },
    onError: (error) =>
      toast.error(t('Oturumlar kapatılamadı'), error instanceof ApiError ? error.message : ''),
  })

  const sessions = data ?? []
  if (isLoading) return <LoadingBlock />

  return (
    <>
      <CardHeader
        title={t('Etkin oturumlar')}
        description={t('Hesabınıza bağlı, süresi dolmamış oturum anahtarları.')}
        action={
          sessions.length > 0 && (
            <Button variant="danger" size="sm" loading={revoke.isPending} onClick={() => revoke.mutate()}>
              <LogOut className="size-4" /> {t('Tümünü kapat')}</Button>
          )
        }
      />
      {sessions.length === 0 ? (
        <CardBody>
          <p className="muted-text text-sm">{t('Etkin oturum bulunmuyor.')}</p>
        </CardBody>
      ) : (
        <ul className="divide-y divide-[var(--border)]">
          {sessions.map((session) => (
            <li key={session.id} className="flex flex-wrap items-center gap-3 px-5 py-3">
              <Monitor className="muted-text size-4 shrink-0" />
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-medium">
                  {session.user_agent || t('Bilinmeyen istemci')}
                </p>
                <p className="muted-text text-sm">
                  {session.ip_address || t('IP yok')} {t('· Başlangıç')}{' '}{dateTime(session.created_at)}
                </p>
              </div>
              <span className="muted-text tabular text-xs">
                {t('Bitiş')}{' '}{dateTime(session.expires_at)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
