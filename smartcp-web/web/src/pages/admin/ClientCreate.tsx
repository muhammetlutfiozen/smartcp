import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation } from '@tanstack/react-query'
import { UserPlus } from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { t } from '@/i18n'
import { PageHeader } from '@/layouts/Shell'
import { Button, Card, CardBody, CardHeader, Checkbox, Field, Input, useToast } from '@/components/ui'

/** ClientCreate registers a customer from the admin side, through the same
 *  path the public sign-up uses so every rule (banned e-mails, required
 *  address fields) applies. The account is marked verified: staff typed it. */
export default function AdminClientCreate() {
  const toast = useToast()
  const navigate = useNavigate()
  const [form, setForm] = useState({
    first_name: '', last_name: '', company_name: '', is_company: false, email: '', password: '',
    phone_number: '', address1: '', address2: '', city: '', state: '', postcode: '', country: 'TR',
    tax_id: '', tax_office: '', marketing_opt_in: false,
  })
  const set = (key: keyof typeof form, value: string | boolean) => setForm((current) => ({ ...current, [key]: value }))

  const create = useMutation({
    mutationFn: () => api.post<{ id: number }>('/admin/clients', form),
    onSuccess: (result) => {
      toast.success(t('Müşteri oluşturuldu'))
      navigate(`/admin/clients/${result.data.id}`)
    },
    onError: (error) => toast.error(t('Oluşturulamadı'), error instanceof ApiError ? error.message : ''),
  })

  const text = (key: keyof typeof form, label: string, extra: Record<string, unknown> = {}) => (
    <Field label={label}><Input value={String(form[key])} onChange={(event) => set(key, event.target.value)} {...extra} /></Field>
  )

  return (
    <>
      <PageHeader title={t('Yeni Müşteri Ekle')} description={t('Müşteri kaydını personel olarak oluşturun; e-posta doğrulaması gerekmez.')} />
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Card><CardHeader title={t('Kimlik')} /><CardBody className="grid gap-4 sm:grid-cols-2">
            {text('first_name', t('Ad'))}{text('last_name', t('Soyad'))}
            {text('email', t('E-posta'), { type: 'email' })}{text('phone_number', t('Telefon'))}
            <div className="sm:col-span-2"><Checkbox label={t('Kurumsal müşteri')} checked={form.is_company} onChange={(event) => set('is_company', event.target.checked)} /></div>
            {form.is_company && <>{text('company_name', t('Şirket adı'))}{text('tax_id', t('Vergi numarası'))}{text('tax_office', t('Vergi dairesi'))}</>}
          </CardBody></Card>
          <Card><CardHeader title={t('Adres')} /><CardBody className="grid gap-4 sm:grid-cols-2">
            <div className="sm:col-span-2">{text('address1', t('Adres'))}</div>
            <div className="sm:col-span-2">{text('address2', t('Adres (devam)'))}</div>
            {text('city', t('Şehir'))}{text('state', t('İlçe / Eyalet'))}{text('postcode', t('Posta kodu'))}
            {text('country', t('Ülke kodu'), { placeholder: 'TR', maxLength: 2 })}
          </CardBody></Card>
        </div>
        <div className="space-y-6">
          <Card><CardHeader title={t('Giriş')} /><CardBody className="space-y-4">
            <Field label={t('Parola')} hint={t('En az 8 karakter. Müşteriye iletin ya da ilk girişte sıfırlatın.')}><Input type="password" autoComplete="new-password" value={form.password} onChange={(event) => set('password', event.target.value)} /></Field>
            <Checkbox label={t('Pazarlama e-postalarına izin')} checked={form.marketing_opt_in} onChange={(event) => set('marketing_opt_in', event.target.checked)} />
            <Button className="w-full justify-center" loading={create.isPending} onClick={() => create.mutate()} disabled={!form.email || !form.first_name || form.password.length < 8}>
              <UserPlus className="size-4" /> {t('Müşteriyi oluştur')}
            </Button>
          </CardBody></Card>
        </div>
      </div>
    </>
  )
}
