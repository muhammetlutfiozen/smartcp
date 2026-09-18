import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Trash2, UserRound } from 'lucide-react'
import { ApiError, api, fetchData } from '@/lib/api'
import { COUNTRIES } from '@/lib/countries'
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
import { t } from '@/i18n'

interface Contact {
  id: number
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
  type: string
  email_general: boolean
  email_invoice: boolean
  email_support: boolean
  email_product: boolean
  email_domain: boolean
}

const CONTACT_TYPES: Record<string, string> = {
  general: 'Genel',
  billing: 'Muhasebe',
  technical: 'Teknik',
  admin: 'Yetkili',
}

const BLANK: Omit<Contact, 'id'> = {
  first_name: '',
  last_name: '',
  company_name: '',
  email: '',
  address1: '',
  address2: '',
  city: '',
  state: '',
  postcode: '',
  country: 'TR',
  phone_number: '',
  type: 'general',
  email_general: true,
  email_invoice: false,
  email_support: false,
  email_product: false,
  email_domain: false,
}

/** ContactsPanel manages the additional contacts on the account, each of which
 *  can be opted in to its own set of notification e-mails. */
export function ContactsPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<(Omit<Contact, 'id'> & { id?: number }) | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<Contact | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'contacts'],
    queryFn: () => fetchData<Contact[]>('/client/contacts'),
  })

  const save = useMutation({
    mutationFn: () => {
      const body = { ...editing }
      delete body.id
      return editing?.id
        ? api.put(`/client/contacts/${editing.id}`, body)
        : api.post('/client/contacts', body)
    },
    onSuccess: () => {
      toast.success(t('İletişim kişisi kaydedildi'))
      queryClient.invalidateQueries({ queryKey: ['client', 'contacts'] })
      setEditing(null)
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const remove = useMutation({
    mutationFn: (id: number) => api.delete(`/client/contacts/${id}`),
    onSuccess: () => {
      toast.success(t('İletişim kişisi silindi'))
      queryClient.invalidateQueries({ queryKey: ['client', 'contacts'] })
      setConfirmDelete(null)
    },
    onError: (error) =>
      toast.error(t('Silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  const contacts = data ?? []
  const set = (key: keyof Omit<Contact, 'id'>) => (value: string | boolean) =>
    setEditing((current) => (current ? { ...current, [key]: value } : current))

  if (isLoading) return <LoadingBlock />

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">{t('İletişim kişileri')}</h3>
            <p className="muted-text text-sm">
              {t('Fatura, destek ve alan adı bildirimlerini ayrı adreslere yönlendirin.')}</p>
          </div>
          <Button size="sm" onClick={() => setEditing({ ...BLANK })}>
            <Plus className="size-4" /> {t('Kişi ekle')}</Button>
        </div>

        {contacts.length === 0 ? (
          <EmptyState
            icon={<UserRound className="size-6" />}
            title={t('Ek iletişim kişisi yok')}
            description={t('Hesabınıza muhasebe veya teknik iletişim kişisi ekleyebilirsiniz.')}
          />
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {contacts.map((contact) => (
              <li key={contact.id} className="flex flex-wrap items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">
                    {contact.first_name} {contact.last_name}
                  </p>
                  <p className="muted-text text-sm">{contact.email}</p>
                </div>
                <Badge tone="neutral">{CONTACT_TYPES[contact.type] ?? contact.type}</Badge>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setEditing({ ...contact })}
                  aria-label={t('{0} kişisini düzenle', { 0: contact.first_name })}
                >
                  <Pencil className="size-4" />
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setConfirmDelete(contact)}
                  aria-label={t('{0} kişisini sil', { 0: contact.first_name })}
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
        title={editing?.id ? t('İletişim kişisini düzenle') : t('Yeni iletişim kişisi')}
        size="lg"
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button loading={save.isPending} onClick={() => save.mutate()}>
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t('Ad')} htmlFor="c-first" required>
              <Input
                id="c-first"
                value={editing.first_name}
                onChange={(event) => set('first_name')(event.target.value)}
              />
            </Field>
            <Field label={t('Soyad')} htmlFor="c-last" required>
              <Input
                id="c-last"
                value={editing.last_name}
                onChange={(event) => set('last_name')(event.target.value)}
              />
            </Field>
            <Field label={t('E-posta')} htmlFor="c-mail" required className="sm:col-span-2">
              <Input
                id="c-mail"
                type="email"
                value={editing.email}
                onChange={(event) => set('email')(event.target.value)}
              />
            </Field>
            <Field label={t('Şirket')} htmlFor="c-company">
              <Input
                id="c-company"
                value={editing.company_name}
                onChange={(event) => set('company_name')(event.target.value)}
              />
            </Field>
            <Field label={t('Telefon')} htmlFor="c-phone">
              <Input
                id="c-phone"
                value={editing.phone_number}
                onChange={(event) => set('phone_number')(event.target.value)}
              />
            </Field>
            <Field label={t('Adres')} htmlFor="c-addr" className="sm:col-span-2">
              <Textarea
                id="c-addr"
                rows={2}
                value={editing.address1}
                onChange={(event) => set('address1')(event.target.value)}
              />
            </Field>
            <Field label={t('Şehir')} htmlFor="c-city">
              <Input
                id="c-city"
                value={editing.city}
                onChange={(event) => set('city')(event.target.value)}
              />
            </Field>
            <Field label={t('Posta kodu')} htmlFor="c-post">
              <Input
                id="c-post"
                value={editing.postcode}
                onChange={(event) => set('postcode')(event.target.value)}
              />
            </Field>
            <Field label={t('Ülke')} htmlFor="c-country">
              <Select
                id="c-country"
                value={editing.country}
                onChange={(event) => set('country')(event.target.value)}
              >
                {COUNTRIES.map((country) => (
                  <option key={country.code} value={country.code}>
                    {country.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t('Kişi tipi')} htmlFor="c-type">
              <Select
                id="c-type"
                value={editing.type}
                onChange={(event) => set('type')(event.target.value)}
              >
                {Object.entries(CONTACT_TYPES).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </Select>
            </Field>

            <fieldset className="sm:col-span-2">
              <legend className="data-label mb-2">{t('Bu kişiye gönderilecek e-postalar')}</legend>
              <div className="grid gap-2 sm:grid-cols-2">
                <Checkbox
                  label={t('Genel duyurular')}
                  checked={editing.email_general}
                  onChange={(event) => set('email_general')(event.target.checked)}
                />
                <Checkbox
                  label={t('Fatura ve ödeme')}
                  checked={editing.email_invoice}
                  onChange={(event) => set('email_invoice')(event.target.checked)}
                />
                <Checkbox
                  label={t('Destek talepleri')}
                  checked={editing.email_support}
                  onChange={(event) => set('email_support')(event.target.checked)}
                />
                <Checkbox
                  label={t('Hizmet bildirimleri')}
                  checked={editing.email_product}
                  onChange={(event) => set('email_product')(event.target.checked)}
                />
                <Checkbox
                  label={t('Alan adı bildirimleri')}
                  checked={editing.email_domain}
                  onChange={(event) => set('email_domain')(event.target.checked)}
                />
              </div>
            </fieldset>
          </div>
        )}
      </Modal>

      <Modal
        open={!!confirmDelete}
        onClose={() => setConfirmDelete(null)}
        title={t('İletişim kişisini sil')}
        description={
          confirmDelete
            ? t('{0} {1} kaydı silinecek.', { 0: confirmDelete.first_name, 1: confirmDelete.last_name })
            : undefined
        }
        footer={
          confirmDelete && (
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setConfirmDelete(null)}>
                {t('Vazgeç')}</Button>
              <Button
                variant="danger"
                loading={remove.isPending}
                onClick={() => remove.mutate(confirmDelete.id)}
              >
                {t('Sil')}</Button>
            </div>
          )
        }
      >
        <p className="text-sm">{t('Bu işlem geri alınamaz.')}</p>
      </Modal>
    </>
  )
}

interface FieldDefinition {
  id: number
  field_name: string
  field_type: string
  description: string
  options: string[] | null
  required: boolean
  value: string
}

/** CustomFieldsPanel renders the operator-defined account fields. It hides
 *  itself when no client fields are configured. */
export function CustomFieldsPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [values, setValues] = useState<Record<string, string>>({})

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'custom-fields'],
    queryFn: () => fetchData<FieldDefinition[]>('/client/custom-fields'),
  })

  useEffect(() => {
    if (!data) return
    setValues(Object.fromEntries(data.map((field) => [String(field.id), field.value])))
  }, [data])

  const save = useMutation({
    mutationFn: () => api.put('/client/custom-fields', values),
    onSuccess: () => {
      toast.success(t('Alanlar kaydedildi'))
      queryClient.invalidateQueries({ queryKey: ['client', 'custom-fields'] })
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const fields = data ?? []
  if (isLoading || fields.length === 0) return null

  const set = (id: number) => (value: string) =>
    setValues((current) => ({ ...current, [String(id)]: value }))

  return (
    <section className="space-y-4 border-t border-[var(--border)] pt-6">
      <div>
        <h3 className="text-sm font-semibold">{t('Ek hesap bilgileri')}</h3>
        <p className="muted-text text-sm">{t('Hesabınız için tanımlanmış alanlar.')}</p>
      </div>

      <div className="grid max-w-2xl gap-4 sm:grid-cols-2">
        {fields.map((field) => {
          const id = `cf-${field.id}`
          const value = values[String(field.id)] ?? ''
          return (
            <Field
              key={field.id}
              label={field.field_name}
              htmlFor={id}
              required={field.required}
              hint={field.description || undefined}
            >
              {field.field_type === 'dropdown' ? (
                <Select id={id} value={value} onChange={(event) => set(field.id)(event.target.value)}>
                  <option value="">{t('Seçiniz…')}</option>
                  {(field.options ?? []).map((option) => (
                    <option key={option} value={option}>
                      {option}
                    </option>
                  ))}
                </Select>
              ) : field.field_type === 'textarea' ? (
                <Textarea
                  id={id}
                  rows={3}
                  value={value}
                  onChange={(event) => set(field.id)(event.target.value)}
                />
              ) : field.field_type === 'tickbox' ? (
                <Checkbox
                  label={field.description || field.field_name}
                  checked={value === 'on' || value === '1' || value === 'true'}
                  onChange={(event) => set(field.id)(event.target.checked ? 'on' : '')}
                />
              ) : (
                <Input
                  id={id}
                  type={field.field_type === 'date' ? 'date' : 'text'}
                  value={value}
                  onChange={(event) => set(field.id)(event.target.value)}
                />
              )}
            </Field>
          )
        })}
      </div>

      <Button loading={save.isPending} onClick={() => save.mutate()}>
        {t('Alanları kaydet')}</Button>
    </section>
  )
}
