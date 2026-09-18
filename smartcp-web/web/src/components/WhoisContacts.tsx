import { useEffect, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Copy, Save } from 'lucide-react'
import { ApiError, api, fetchData } from '@/lib/api'
import { COUNTRIES } from '@/lib/countries'
import {
  Button,
  Card,
  CardBody,
  CardHeader,
  Field,
  Input,
  LoadingBlock,
  Select,
  Tabs,
  useToast,
} from '@/components/ui'
import { t } from '@/i18n'

export interface DomainContact {
  first_name: string
  last_name: string
  company?: string
  email: string
  address1: string
  address2?: string
  city: string
  state: string
  postcode: string
  country: string
  phone: string
  fax?: string
}

type ContactRole = 'registrant' | 'admin' | 'tech' | 'billing'

interface ContactSet {
  registrant: DomainContact
  admin: DomainContact
  tech: DomainContact
  billing: DomainContact
}

const ROLES: { id: ContactRole; label: string }[] = [
  { id: 'registrant', label: t('Sahip') },
  { id: 'admin', label: t('Yönetici') },
  { id: 'tech', label: t('Teknik') },
  { id: 'billing', label: t('Muhasebe') },
]

const BLANK: DomainContact = {
  first_name: '',
  last_name: '',
  company: '',
  email: '',
  address1: '',
  address2: '',
  city: '',
  state: '',
  postcode: '',
  country: 'TR',
  phone: '',
  fax: '',
}

/** WhoisContacts edits the four registrar contact roles a domain carries.
 *  Registrars reject partial sets, so all four are always submitted together. */
export function WhoisContacts({ domainID }: { domainID: string }) {
  const toast = useToast()
  const [role, setRole] = useState<ContactRole>('registrant')
  const [contacts, setContacts] = useState<ContactSet | null>(null)

  const { data, isLoading, error } = useQuery({
    queryKey: ['client', 'domain', domainID, 'contacts'],
    queryFn: () => fetchData<ContactSet>(`/client/domains/${domainID}/contacts`),
    retry: false,
  })

  useEffect(() => {
    if (!data) return
    setContacts({
      registrant: { ...BLANK, ...data.registrant },
      admin: { ...BLANK, ...data.admin },
      tech: { ...BLANK, ...data.tech },
      billing: { ...BLANK, ...data.billing },
    })
  }, [data])

  const save = useMutation({
    mutationFn: () => api.put(`/client/domains/${domainID}/contacts`, contacts),
    onSuccess: () => toast.success(t('İletişim bilgileri kayıt firmasına gönderildi')),
    onError: (err) =>
      toast.error(t('Kaydedilemedi'), err instanceof ApiError ? err.message : ''),
  })

  if (isLoading) {
    return (
      <Card>
        <LoadingBlock rows={5} />
      </Card>
    )
  }

  // A registrar that does not expose WHOIS contacts is normal, not an error to
  // shout about — the section simply hides itself.
  if (error || !contacts) return null

  const current = contacts[role]
  const set = (key: keyof DomainContact) => (value: string) =>
    setContacts({ ...contacts, [role]: { ...current, [key]: value } })

  function copyFromRegistrant() {
    if (!contacts) return
    setContacts({ ...contacts, [role]: { ...contacts.registrant } })
    toast.success(t('Sahip bilgileri kopyalandı'))
  }

  return (
    <Card>
      <CardHeader
        title={t('WHOIS iletişim bilgileri')}
        description={t('Kayıt firmasında görünen resmi iletişim kayıtları.')}
        action={
          role !== 'registrant' && (
            <Button variant="ghost" size="sm" onClick={copyFromRegistrant}>
              <Copy className="size-4" /> {t('Sahipten kopyala')}</Button>
          )
        }
      />
      <Tabs
        tabs={ROLES.map((item) => ({ id: item.id, label: item.label }))}
        active={role}
        onChange={(value) => setRole(value as ContactRole)}
      />
      <CardBody className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t('Ad')} htmlFor={`wc-${role}-first`} required>
            <Input
              id={`wc-${role}-first`}
              value={current.first_name}
              onChange={(event) => set('first_name')(event.target.value)}
            />
          </Field>
          <Field label={t('Soyad')} htmlFor={`wc-${role}-last`} required>
            <Input
              id={`wc-${role}-last`}
              value={current.last_name}
              onChange={(event) => set('last_name')(event.target.value)}
            />
          </Field>
          <Field label={t('Şirket')} htmlFor={`wc-${role}-company`}>
            <Input
              id={`wc-${role}-company`}
              value={current.company ?? ''}
              onChange={(event) => set('company')(event.target.value)}
            />
          </Field>
          <Field label={t('E-posta')} htmlFor={`wc-${role}-email`} required>
            <Input
              id={`wc-${role}-email`}
              type="email"
              value={current.email}
              onChange={(event) => set('email')(event.target.value)}
            />
          </Field>
          <Field label={t('Adres')} htmlFor={`wc-${role}-addr`} required className="sm:col-span-2">
            <Input
              id={`wc-${role}-addr`}
              value={current.address1}
              onChange={(event) => set('address1')(event.target.value)}
            />
          </Field>
          <Field label={t('Şehir')} htmlFor={`wc-${role}-city`} required>
            <Input
              id={`wc-${role}-city`}
              value={current.city}
              onChange={(event) => set('city')(event.target.value)}
            />
          </Field>
          <Field label={t('İlçe / eyalet')} htmlFor={`wc-${role}-state`}>
            <Input
              id={`wc-${role}-state`}
              value={current.state}
              onChange={(event) => set('state')(event.target.value)}
            />
          </Field>
          <Field label={t('Posta kodu')} htmlFor={`wc-${role}-post`}>
            <Input
              id={`wc-${role}-post`}
              value={current.postcode}
              onChange={(event) => set('postcode')(event.target.value)}
            />
          </Field>
          <Field label={t('Ülke')} htmlFor={`wc-${role}-country`} required>
            <Select
              id={`wc-${role}-country`}
              value={current.country}
              onChange={(event) => set('country')(event.target.value)}
            >
              {COUNTRIES.map((country) => (
                <option key={country.code} value={country.code}>
                  {country.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t('Telefon')} htmlFor={`wc-${role}-phone`} required>
            <Input
              id={`wc-${role}-phone`}
              value={current.phone}
              onChange={(event) => set('phone')(event.target.value)}
            />
          </Field>
        </div>

        <Button onClick={() => save.mutate()} loading={save.isPending}>
          <Save className="size-4" /> {t('Tüm iletişim kayıtlarını gönder')}</Button>
      </CardBody>
    </Card>
  )
}
