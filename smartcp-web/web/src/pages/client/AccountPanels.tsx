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
      toast.success('İletişim kişisi kaydedildi')
      queryClient.invalidateQueries({ queryKey: ['client', 'contacts'] })
      setEditing(null)
    },
    onError: (error) =>
      toast.error('Kaydedilemedi', error instanceof ApiError ? error.message : ''),
  })

  const remove = useMutation({
    mutationFn: (id: number) => api.delete(`/client/contacts/${id}`),
    onSuccess: () => {
      toast.success('İletişim kişisi silindi')
      queryClient.invalidateQueries({ queryKey: ['client', 'contacts'] })
      setConfirmDelete(null)
    },
    onError: (error) =>
      toast.error('Silinemedi', error instanceof ApiError ? error.message : ''),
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
            <h3 className="text-sm font-semibold">İletişim kişileri</h3>
            <p className="muted-text text-sm">
              Fatura, destek ve alan adı bildirimlerini ayrı adreslere yönlendirin.
            </p>
          </div>
          <Button size="sm" onClick={() => setEditing({ ...BLANK })}>
            <Plus className="size-4" /> Kişi ekle
          </Button>
        </div>

        {contacts.length === 0 ? (
          <EmptyState
            icon={<UserRound className="size-6" />}
            title="Ek iletişim kişisi yok"
            description="Hesabınıza muhasebe veya teknik iletişim kişisi ekleyebilirsiniz."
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
                  aria-label={`${contact.first_name} kişisini düzenle`}
                >
                  <Pencil className="size-4" />
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setConfirmDelete(contact)}
                  aria-label={`${contact.first_name} kişisini sil`}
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
        title={editing?.id ? 'İletişim kişisini düzenle' : 'Yeni iletişim kişisi'}
        size="lg"
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              Vazgeç
            </Button>
            <Button loading={save.isPending} onClick={() => save.mutate()}>
              Kaydet
            </Button>
          </div>
        }
      >
        {editing && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Ad" htmlFor="c-first" required>
              <Input
                id="c-first"
                value={editing.first_name}
                onChange={(event) => set('first_name')(event.target.value)}
              />
            </Field>
            <Field label="Soyad" htmlFor="c-last" required>
              <Input
                id="c-last"
                value={editing.last_name}
                onChange={(event) => set('last_name')(event.target.value)}
              />
            </Field>
            <Field label="E-posta" htmlFor="c-mail" required className="sm:col-span-2">
              <Input
                id="c-mail"
                type="email"
                value={editing.email}
                onChange={(event) => set('email')(event.target.value)}
              />
            </Field>
            <Field label="Şirket" htmlFor="c-company">
              <Input
                id="c-company"
                value={editing.company_name}
                onChange={(event) => set('company_name')(event.target.value)}
              />
            </Field>
            <Field label="Telefon" htmlFor="c-phone">
              <Input
                id="c-phone"
                value={editing.phone_number}
                onChange={(event) => set('phone_number')(event.target.value)}
              />
            </Field>
            <Field label="Adres" htmlFor="c-addr" className="sm:col-span-2">
              <Textarea
                id="c-addr"
                rows={2}
                value={editing.address1}
                onChange={(event) => set('address1')(event.target.value)}
              />
            </Field>
            <Field label="Şehir" htmlFor="c-city">
              <Input
                id="c-city"
                value={editing.city}
                onChange={(event) => set('city')(event.target.value)}
              />
            </Field>
            <Field label="Posta kodu" htmlFor="c-post">
              <Input
                id="c-post"
                value={editing.postcode}
                onChange={(event) => set('postcode')(event.target.value)}
              />
            </Field>
            <Field label="Ülke" htmlFor="c-country">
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
            <Field label="Kişi tipi" htmlFor="c-type">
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
              <legend className="data-label mb-2">Bu kişiye gönderilecek e-postalar</legend>
              <div className="grid gap-2 sm:grid-cols-2">
                <Checkbox
                  label="Genel duyurular"
                  checked={editing.email_general}
                  onChange={(event) => set('email_general')(event.target.checked)}
                />
                <Checkbox
                  label="Fatura ve ödeme"
                  checked={editing.email_invoice}
                  onChange={(event) => set('email_invoice')(event.target.checked)}
                />
                <Checkbox
                  label="Destek talepleri"
                  checked={editing.email_support}
                  onChange={(event) => set('email_support')(event.target.checked)}
                />
                <Checkbox
                  label="Hizmet bildirimleri"
                  checked={editing.email_product}
                  onChange={(event) => set('email_product')(event.target.checked)}
                />
                <Checkbox
                  label="Alan adı bildirimleri"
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
        title="İletişim kişisini sil"
        description={
          confirmDelete
            ? `${confirmDelete.first_name} ${confirmDelete.last_name} kaydı silinecek.`
            : undefined
        }
        footer={
          confirmDelete && (
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setConfirmDelete(null)}>
                Vazgeç
              </Button>
              <Button
                variant="danger"
                loading={remove.isPending}
                onClick={() => remove.mutate(confirmDelete.id)}
              >
                Sil
              </Button>
            </div>
          )
        }
      >
        <p className="text-sm">Bu işlem geri alınamaz.</p>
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
      toast.success('Alanlar kaydedildi')
      queryClient.invalidateQueries({ queryKey: ['client', 'custom-fields'] })
    },
    onError: (error) =>
      toast.error('Kaydedilemedi', error instanceof ApiError ? error.message : ''),
  })

  const fields = data ?? []
  if (isLoading || fields.length === 0) return null

  const set = (id: number) => (value: string) =>
    setValues((current) => ({ ...current, [String(id)]: value }))

  return (
    <section className="space-y-4 border-t border-[var(--border)] pt-6">
      <div>
        <h3 className="text-sm font-semibold">Ek hesap bilgileri</h3>
        <p className="muted-text text-sm">Hesabınız için tanımlanmış alanlar.</p>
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
                  <option value="">Seçiniz…</option>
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
        Alanları kaydet
      </Button>
    </section>
  )
}
