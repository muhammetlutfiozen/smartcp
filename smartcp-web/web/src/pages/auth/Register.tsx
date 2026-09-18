import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { AuthShell } from './AuthShell'
import { api, ApiError } from '@/lib/api'
import { Button, Checkbox, Field, Input, Select, useToast } from '@/components/ui'
import { COUNTRIES } from '@/lib/countries'
import { t } from '@/i18n'

export function Register() {
  const navigate = useNavigate()
  const toast = useToast()

  const [form, setForm] = useState({
    first_name: '', last_name: '', email: '', password: '', company_name: '',
    address1: '', city: '', state: '', postcode: '', country: 'TR',
    phone_number: '', tax_id: '', tax_office: '',
  })
  const [isCompany, setIsCompany] = useState(false)
  const [optIn, setOptIn] = useState(false)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [message, setMessage] = useState('')
  const [loading, setLoading] = useState(false)

  const set = (key: keyof typeof form) => (event: { target: { value: string } }) =>
    setForm((current) => ({ ...current, [key]: event.target.value }))

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setErrors({})
    setMessage('')
    setLoading(true)
    try {
      await api.post('/auth/register', { ...form, is_company: isCompany, marketing_opt_in: optIn }, { anonymous: true })
      toast.success(t('Hesabınız oluşturuldu'), t('E-posta adresinize doğrulama bağlantısı gönderildi.'))
      navigate('/login', { replace: true })
    } catch (caught) {
      if (caught instanceof ApiError) {
        setErrors(caught.fields)
        setMessage(caught.message)
      } else {
        setMessage(t('Kayıt tamamlanamadı'))
      }
      setLoading(false)
    }
  }

  return (
    <AuthShell
      title={t('Hesap oluşturun')}
      description={t('Birkaç dakikada hesabınızı açın ve hizmet almaya başlayın.')}
      footer={
        <p className="muted-text">
          {t('Zaten hesabınız var mı?')}{' '}
          <Link to="/login" className="font-medium text-[var(--primary)] hover:underline">
            {t('Giriş yapın')}</Link>
        </p>
      }
    >
      <form onSubmit={submit} className="space-y-4" noValidate>
        {message && (
          <div
            role="alert"
            className="rounded-lg border border-[var(--danger)]/30 bg-[var(--danger-bg)] px-3 py-2.5 text-sm text-[var(--danger)]"
          >
            {message}
          </div>
        )}

        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t('Ad')} htmlFor="first_name" required error={errors.first_name}>
            <Input id="first_name" autoComplete="given-name" required value={form.first_name} onChange={set('first_name')} />
          </Field>
          <Field label={t('Soyad')} htmlFor="last_name" required error={errors.last_name}>
            <Input id="last_name" autoComplete="family-name" required value={form.last_name} onChange={set('last_name')} />
          </Field>
        </div>

        <Field label={t('E-posta adresi')} htmlFor="email" required error={errors.email}>
          <Input id="email" type="email" autoComplete="email" required value={form.email} onChange={set('email')} />
        </Field>

        <Field
          label={t('Şifre')}
          htmlFor="password"
          required
          error={errors.password}
          hint={t('En az 8 karakter.')}
        >
          <Input id="password" type="password" autoComplete="new-password" minLength={8} required value={form.password} onChange={set('password')} />
        </Field>

        <Field label={t('Telefon')} htmlFor="phone_number" required error={errors.phone_number}>
          <Input id="phone_number" type="tel" autoComplete="tel" required value={form.phone_number} onChange={set('phone_number')} />
        </Field>

        <Checkbox
          label={t('Kurumsal hesap')}
          description={t('Fatura şirket adına düzenlenir.')}
          checked={isCompany}
          onChange={(event) => setIsCompany(event.target.checked)}
        />

        {isCompany && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t('Şirket adı')} htmlFor="company_name" required error={errors.company_name}>
              <Input id="company_name" autoComplete="organization" value={form.company_name} onChange={set('company_name')} />
            </Field>
            <Field label={t('Vergi numarası')} htmlFor="tax_id" error={errors.tax_id}>
              <Input id="tax_id" inputMode="numeric" value={form.tax_id} onChange={set('tax_id')} />
            </Field>
            <Field label={t('Vergi dairesi')} htmlFor="tax_office" error={errors.tax_office} className="sm:col-span-2">
              <Input id="tax_office" value={form.tax_office} onChange={set('tax_office')} />
            </Field>
          </div>
        )}

        <Field label={t('Adres')} htmlFor="address1" required error={errors.address1}>
          <Input id="address1" autoComplete="address-line1" required value={form.address1} onChange={set('address1')} />
        </Field>

        <div className="grid gap-4 sm:grid-cols-3">
          <Field label={t('Şehir')} htmlFor="city" required error={errors.city}>
            <Input id="city" autoComplete="address-level2" required value={form.city} onChange={set('city')} />
          </Field>
          <Field label={t('İlçe / Eyalet')} htmlFor="state" error={errors.state}>
            <Input id="state" autoComplete="address-level1" value={form.state} onChange={set('state')} />
          </Field>
          <Field label={t('Posta kodu')} htmlFor="postcode" error={errors.postcode}>
            <Input id="postcode" autoComplete="postal-code" value={form.postcode} onChange={set('postcode')} />
          </Field>
        </div>

        <Field label={t('Ülke')} htmlFor="country" required error={errors.country}>
          <Select id="country" autoComplete="country" required value={form.country} onChange={set('country')}>
            {COUNTRIES.map((country) => (
              <option key={country.code} value={country.code}>
                {country.name}
              </option>
            ))}
          </Select>
        </Field>

        <Checkbox
          label={t('Kampanya ve duyuru e-postaları almak istiyorum')}
          checked={optIn}
          onChange={(event) => setOptIn(event.target.checked)}
        />

        <Button type="submit" loading={loading} className="w-full justify-center" size="lg">
          {t('Hesap oluştur')}</Button>
      </form>
    </AuthShell>
  )
}
