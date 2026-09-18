import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Save, ShieldCheck, ShieldOff } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { COUNTRIES } from '@/lib/countries'
import {
  Badge, Button, Card, CardBody, Field, Input, LoadingBlock, Modal,
  Select, Tabs, useToast,
} from '@/components/ui'
import { ContactsPanel, CustomFieldsPanel } from './AccountPanels'

interface Profile {
  first_name: string
  last_name: string
  company_name: string
  email: string
  address1: string
  address2: string
  city: string
  state: string
  postcode: string
  country: string
  phone_number: string
  tax_id: string
  tax_office: string
  is_company: boolean
  language: string
  marketing_opt_in: boolean
  user?: { two_factor_enabled: boolean }
}

export default function ClientProfile() {
  const [tab, setTab] = useState('bilgiler')

  return (
    <>
      <PageHeader title="Hesap Ayarları" description="Bilgilerinizi ve güvenlik ayarlarınızı yönetin." />
      <Card>
        <Tabs
          tabs={[
            { id: 'bilgiler', label: 'Hesap bilgileri' },
            { id: 'contacts', label: 'İletişim kişileri' },
            { id: 'security', label: 'Güvenlik' },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'bilgiler' && <ProfileForm />}
        {tab === 'contacts' && <ContactsPanel />}
        {tab === 'security' && <SecurityPanel />}
      </Card>
    </>
  )
}

function ProfileForm() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form, setForm] = useState<Profile | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'profile'],
    queryFn: () => fetchData<Profile>('/client/profile'),
  })

  useEffect(() => {
    if (data) setForm(data)
  }, [data])

  const save = useMutation({
    mutationFn: () =>
      api.put('/client/profile', {
        first_name: form?.first_name ?? '',
        last_name: form?.last_name ?? '',
        company_name: form?.company_name ?? '',
        address1: form?.address1 ?? '',
        address2: form?.address2 ?? '',
        city: form?.city ?? '',
        state: form?.state ?? '',
        postcode: form?.postcode ?? '',
        country: form?.country ?? 'TR',
        phone_number: form?.phone_number ?? '',
        tax_id: form?.tax_id ?? '',
        tax_office: form?.tax_office ?? '',
        is_company: form?.is_company ?? false,
        language: form?.language ?? 'tr',
        marketing_opt_in: form?.marketing_opt_in ?? false,
      }),
    onSuccess: () => {
      toast.success('Bilgileriniz güncellendi')
      setErrors({})
      void queryClient.invalidateQueries({ queryKey: ['client', 'profile'] })
    },
    onError: (error) => {
      if (error instanceof ApiError) {
        setErrors(error.fields)
        toast.error('Kaydedilemedi', error.message)
      }
    },
  })

  if (isLoading || !form) return <LoadingBlock rows={8} />

  const set = (key: keyof Profile) => (event: { target: { value: string } }) =>
    setForm({ ...form, [key]: event.target.value })

  return (
    <CardBody className="space-y-5">
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label="Ad" htmlFor="first_name" required error={errors.first_name}>
          <Input id="first_name" value={form.first_name} onChange={set('first_name')} />
        </Field>
        <Field label="Soyad" htmlFor="last_name" required error={errors.last_name}>
          <Input id="last_name" value={form.last_name} onChange={set('last_name')} />
        </Field>
      </div>

      <Field label="E-posta" htmlFor="email" hint="E-posta değişikliği için destek ekibine yazın.">
        <Input id="email" value={form.email} disabled />
      </Field>

      <Field label="Telefon" htmlFor="phone" required error={errors.phone_number}>
        <Input id="phone" type="tel" value={form.phone_number} onChange={set('phone_number')} />
      </Field>

      <div className="grid gap-4 sm:grid-cols-2">
        <Field label="Şirket adı" htmlFor="company" error={errors.company_name}>
          <Input id="company" value={form.company_name} onChange={set('company_name')} />
        </Field>
        <Field label="Vergi numarası" htmlFor="tax_id" error={errors.tax_id}>
          <Input id="tax_id" value={form.tax_id} onChange={set('tax_id')} />
        </Field>
      </div>

      <Field label="Adres" htmlFor="address1" required error={errors.address1}>
        <Input id="address1" value={form.address1} onChange={set('address1')} />
      </Field>

      <div className="grid gap-4 sm:grid-cols-3">
        <Field label="Şehir" htmlFor="city" required error={errors.city}>
          <Input id="city" value={form.city} onChange={set('city')} />
        </Field>
        <Field label="İlçe / Eyalet" htmlFor="state" error={errors.state}>
          <Input id="state" value={form.state} onChange={set('state')} />
        </Field>
        <Field label="Posta kodu" htmlFor="postcode" error={errors.postcode}>
          <Input id="postcode" value={form.postcode} onChange={set('postcode')} />
        </Field>
      </div>

      <Field label="Ülke" htmlFor="country" required error={errors.country}>
        <Select id="country" value={form.country} onChange={set('country')}>
          {COUNTRIES.map((country) => (
            <option key={country.code} value={country.code}>
              {country.name}
            </option>
          ))}
        </Select>
      </Field>

      <div className="flex justify-end">
        <Button onClick={() => save.mutate()} loading={save.isPending}>
          <Save className="size-4" />
          Kaydet
        </Button>
      </div>

      <CustomFieldsPanel />
    </CardBody>
  )
}

function SecurityPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [passwords, setPasswords] = useState({ current: '', next: '', confirm: '' })
  const [setup, setSetup] = useState<{ qr_code: string; secret: string; recovery_codes: string[] } | null>(null)
  const [code, setCode] = useState('')
  const [disableOpen, setDisableOpen] = useState(false)
  const [disablePassword, setDisablePassword] = useState('')

  const { data: profile } = useQuery({
    queryKey: ['client', 'profile'],
    queryFn: () => fetchData<Profile>('/client/profile'),
  })
  const twoFactorOn = profile?.user?.two_factor_enabled ?? false

  const changePassword = useMutation({
    mutationFn: () =>
      api.post('/client/profile/password', {
        current_password: passwords.current,
        new_password: passwords.next,
        confirm_password: passwords.confirm,
      }),
    onSuccess: () => {
      toast.success('Şifreniz güncellendi', 'Diğer cihazlardaki oturumlarınız kapatıldı.')
      setPasswords({ current: '', next: '', confirm: '' })
    },
    onError: (error) =>
      toast.error('Şifre değiştirilemedi', error instanceof ApiError ? error.message : ''),
  })

  const start2FA = useMutation({
    mutationFn: () =>
      api.post<{ qr_code: string; secret: string; recovery_codes: string[] }>(
        '/client/profile/2fa/setup',
      ),
    onSuccess: ({ data }) => setSetup(data),
    onError: (error) =>
      toast.error('Kurulum başlatılamadı', error instanceof ApiError ? error.message : ''),
  })

  const confirm2FA = useMutation({
    mutationFn: () => api.post('/client/profile/2fa/confirm', { code }),
    onSuccess: () => {
      toast.success('İki adımlı doğrulama etkinleştirildi')
      queryClient.invalidateQueries({ queryKey: ['client', 'profile'] })
      setSetup(null)
      setCode('')
    },
    onError: (error) =>
      toast.error('Kod doğrulanamadı', error instanceof ApiError ? error.message : ''),
  })

  const disable2FA = useMutation({
    mutationFn: () => api.post('/client/profile/2fa/disable', { password: disablePassword }),
    onSuccess: () => {
      toast.success('İki adımlı doğrulama kapatıldı')
      queryClient.invalidateQueries({ queryKey: ['client', 'profile'] })
      setDisableOpen(false)
      setDisablePassword('')
    },
    onError: (error) =>
      toast.error('Kapatılamadı', error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      <CardBody className="space-y-8">
        <section className="space-y-4">
          <div>
            <h3 className="text-sm font-semibold">Şifre değiştir</h3>
            <p className="muted-text text-sm">
              Şifrenizi değiştirdiğinizde diğer tüm oturumlarınız kapatılır.
            </p>
          </div>
          <div className="grid max-w-lg gap-4">
            <Field label="Mevcut şifre" htmlFor="current" required>
              <Input
                id="current"
                type="password"
                autoComplete="current-password"
                value={passwords.current}
                onChange={(event) => setPasswords({ ...passwords, current: event.target.value })}
              />
            </Field>
            <Field label="Yeni şifre" htmlFor="next" required hint="En az 8 karakter.">
              <Input
                id="next"
                type="password"
                autoComplete="new-password"
                value={passwords.next}
                onChange={(event) => setPasswords({ ...passwords, next: event.target.value })}
              />
            </Field>
            <Field label="Yeni şifre (tekrar)" htmlFor="confirm" required>
              <Input
                id="confirm"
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
                Şifreyi güncelle
              </Button>
            </div>
          </div>
        </section>

        <section className="space-y-3 border-t border-[var(--border)] pt-6">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-sm font-semibold">İki adımlı doğrulama</h3>
            <Badge tone={twoFactorOn ? 'success' : 'neutral'}>
              {twoFactorOn ? 'Etkin' : 'Kapalı'}
            </Badge>
          </div>
          <p className="muted-text text-sm">
            {twoFactorOn
              ? 'Girişlerinizde doğrulama uygulamasındaki kod istenir.'
              : 'Hesabınıza ikinci bir güvenlik katmanı ekleyin.'}
          </p>
          {twoFactorOn ? (
            <Button variant="danger" onClick={() => setDisableOpen(true)}>
              <ShieldOff className="size-4" />
              İki adımlı doğrulamayı kapat
            </Button>
          ) : (
            <Button
              variant="outline"
              onClick={() => start2FA.mutate()}
              loading={start2FA.isPending}
            >
              <ShieldCheck className="size-4" />
              İki adımlı doğrulamayı kur
            </Button>
          )}
        </section>
      </CardBody>

      <Modal
        open={!!setup}
        onClose={() => setSetup(null)}
        title="İki adımlı doğrulama kurulumu"
        description="QR kodu doğrulama uygulamanızla tarayın."
        footer={
          <>
            <Button variant="ghost" onClick={() => setSetup(null)}>
              <ShieldOff className="size-4" />
              Vazgeç
            </Button>
            <Button
              onClick={() => confirm2FA.mutate()}
              loading={confirm2FA.isPending}
              disabled={code.length < 6}
            >
              Etkinleştir
            </Button>
          </>
        }
      >
        {setup && (
          <div className="space-y-5">
            <div className="flex justify-center">
              <img
                src={setup.qr_code}
                alt="İki adımlı doğrulama QR kodu"
                className="size-48 rounded-lg border border-[var(--border)] bg-white p-2"
              />
            </div>
            <Field label="Manuel kurulum anahtarı" htmlFor="secret">
              <Input id="secret" readOnly value={setup.secret} className="font-mono" />
            </Field>
            <div>
              <p className="data-label mb-2">Kurtarma kodları</p>
              <p className="muted-text mb-2 text-xs">
                Telefonunuza erişemezseniz bu kodlarla giriş yapabilirsiniz. Güvenli bir yere
                kaydedin; her kod yalnızca bir kez kullanılabilir.
              </p>
              <div className="grid grid-cols-2 gap-1.5 rounded-lg bg-[var(--muted)] p-3 font-mono text-xs">
                {(setup.recovery_codes ?? []).map((recovery) => (
                  <span key={recovery}>{recovery}</span>
                ))}
              </div>
            </div>
            <Field label="Uygulamadaki 6 haneli kod" htmlFor="totp" required>
              <Input
                id="totp"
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
        title="İki adımlı doğrulamayı kapat"
        description="Onaylamak için hesap şifrenizi girin."
        footer={
          <>
            <Button variant="ghost" onClick={() => setDisableOpen(false)}>
              Vazgeç
            </Button>
            <Button
              variant="danger"
              loading={disable2FA.isPending}
              disabled={!disablePassword}
              onClick={() => disable2FA.mutate()}
            >
              Kapat
            </Button>
          </>
        }
      >
        <Field label="Hesap şifresi" htmlFor="disable-pass" required>
          <Input
            id="disable-pass"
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
