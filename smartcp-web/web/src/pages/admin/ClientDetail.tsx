import { useTabParam } from '@/hooks/useTabParam'
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LogIn, Wallet, StickyNote, KeyRound, Trash2 } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { date, money, initials } from '@/lib/format'
import { status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { useAuth } from '@/hooks/useAuth'
import {
  Badge, Button, Card, CardBody, CardHeader, Field, Input, LoadingBlock,
  Modal, Tabs, Textarea, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

interface ClientDetailData {
  client: {
    id: number
    client_number: string
    first_name: string
    last_name: string
    company_name: string
    email: string
    phone_number: string
    address1: string
    city: string
    country: string
    tax_id: string
    status: string
    credit: string
    currency: string
    created_at: string
    notes: string
  }
  summary: { active_services: number; active_domains: number; unpaid_invoices: number; unpaid_total: string; open_tickets: number }
  services: { id: number; domain: string; status: string; next_due_date: string; product?: { name: string } }[]
  domains: { id: number; domain: string; status: string; expiry_date: string }[]
  invoices: { id: number; number: string; status: string; total: string; invoice_date: string; currency: string }[]
  tickets: { id: number; number: string; subject: string; status: string; last_reply: string }[]
  notes: { id: number; note: string; sticky: boolean; created_at: string }[]
}

export default function AdminClientDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const [tab, setTab] = useTabParam('summary')
  const [creditOpen, setCreditOpen] = useState(false)
  const [noteOpen, setNoteOpen] = useState(false)
  const [passwordOpen, setPasswordOpen] = useState(false)
  const [newPassword, setNewPassword] = useState('')

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'client', id],
    queryFn: () => fetchData<ClientDetailData>(`/admin/clients/${id}`),
    enabled: !!id,
  })

  const loginAs = useMutation({
    mutationFn: () => api.post<{ client_url: string }>(`/admin/clients/${id}/login-as`),
    onSuccess: ({ data: result }) => window.open(result.client_url, '_blank', 'noopener'),
    onError: (error) =>
      toast.error(t('Giriş yapılamadı'), error instanceof ApiError ? error.message : ''),
  })

  const resetPassword = useMutation({
    mutationFn: () =>
      api.post(`/admin/clients/${id}/password`, { password: newPassword }),
    onSuccess: () => {
      toast.success(t('Şifre değiştirildi'), t('Müşterinin açık oturumları kapatıldı.'))
      setPasswordOpen(false)
      setNewPassword('')
    },
    onError: (error) =>
      toast.error(t('Şifre değiştirilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const deleteNote = useMutation({
    mutationFn: (noteID: number) => api.delete(`/admin/clients/${id}/notes/${noteID}`),
    onSuccess: () => {
      toast.success(t('Not silindi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'client', id] })
    },
    onError: (error) =>
      toast.error(t('Not silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  if (isLoading || !data) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const { client, summary } = data
  const info = status('client', client.status)
  const displayName = client.company_name || `${client.first_name} ${client.last_name}`

  return (
    <>
      <PageHeader
        title={displayName}
        description={`${client.client_number} · ${client.email}`}
        breadcrumb={
          <Link to="/admin/clients" className="hover:underline">
            {t('← Müşteriler')}</Link>
        }
        actions={
          <>
            <Badge tone={info.tone} dot>
              {info.label}
            </Badge>
            {can('clients.login_as') && (
              <Button variant="outline" onClick={() => loginAs.mutate()} loading={loginAs.isPending}>
                <LogIn className="size-4" />
                {t('Müşteri olarak giriş')}</Button>
            )}
            {can('clients.edit') && (
              <Button variant="outline" onClick={() => setPasswordOpen(true)}>
                <KeyRound className="size-4" />
                {t('Şifre değiştir')}</Button>
            )}
            {can('clients.manage_credit') && (
              <Button onClick={() => setCreditOpen(true)}>
                <Wallet className="size-4" />
                {t('Bakiye ekle')}</Button>
            )}
          </>
        }
      />

      <div className="grid gap-6 lg:grid-cols-[20rem_1fr]">
        <div className="space-y-6">
          <Card>
            <CardBody className="space-y-4">
              <div className="flex items-center gap-3">
                <span className="flex size-12 items-center justify-center rounded-full bg-[var(--info-bg)] text-sm font-semibold text-[var(--primary)]">
                  {initials(displayName)}
                </span>
                <div className="min-w-0">
                  <p className="truncate font-medium">{displayName}</p>
                  <p className="muted-text truncate text-xs">{client.email}</p>
                </div>
              </div>
              <dl className="space-y-3 border-t border-[var(--border)] pt-4">
                <Row label={t('Telefon')} value={client.phone_number || '—'} />
                <Row label={t('Adres')} value={`${client.address1}, ${client.city}`} />
                <Row label={t('Ülke')} value={client.country} />
                <Row label={t('Vergi no')} value={client.tax_id || '—'} />
                <Row label={t('Kayıt tarihi')} value={date(client.created_at)} />
                <Row
                  label={t('Bakiye')}
                  value={money(client.credit, client.currency)}
                  emphasis={Number(client.credit) > 0}
                />
              </dl>
            </CardBody>
          </Card>

          <Card>
            <CardHeader
              title={t('Notlar')}
              action={
                <Button variant="ghost" size="sm" onClick={() => setNoteOpen(true)}>
                  <StickyNote className="size-4" />
                  {t('Ekle')}</Button>
              }
            />
            {data.notes.length === 0 ? (
              <CardBody>
                <p className="muted-text text-sm">{t('Not yok.')}</p>
              </CardBody>
            ) : (
              <ul className="divide-y divide-[var(--border)]">
                {(data.notes ?? []).map((note) => (
                  <li key={note.id} className="flex items-start gap-2 px-5 py-3">
                    <div className="min-w-0 flex-1">
                      <p className="text-sm whitespace-pre-line">{note.note}</p>
                      <p className="muted-text mt-1 text-xs">{date(note.created_at)}</p>
                    </div>
                    {can('clients.edit') && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => deleteNote.mutate(note.id)}
                        aria-label={t('Notu sil')}
                      >
                        <Trash2 className="size-4" />
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>

        <Card>
          <Tabs
            tabs={[
              { id: 'summary', label: t('Özet') },
              { id: 'services', label: t('Hizmetler'), badge: summary.active_services },
              { id: 'domains', label: t('Alan adları'), badge: summary.active_domains },
              { id: 'invoices', label: t('Faturalar'), badge: summary.unpaid_invoices },
              { id: 'tickets', label: t('Talepler'), badge: summary.open_tickets },
            ]}
            active={tab}
            onChange={setTab}
          />

          {tab === 'summary' && (
            <CardBody className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
              <SummaryTile label={t('Aktif hizmet')} value={summary.active_services} />
              <SummaryTile label={t('Alan adı')} value={summary.active_domains} />
              <SummaryTile label={t('Ödenmemiş fatura')} value={summary.unpaid_invoices} />
              <SummaryTile
                label={t('Bekleyen tutar')}
                value={money(summary.unpaid_total, client.currency)}
              />
            </CardBody>
          )}

          {tab === 'services' && (
            <ItemList
              items={(data.services ?? []).map((service) => ({
                id: service.id,
                to: `/admin/services/${service.id}`,
                primary: service.domain || '—',
                secondary: service.product?.name ?? '',
                meta: date(service.next_due_date),
                badge: status('service', service.status),
              }))}
              empty={t('Hizmet yok')}
            />
          )}

          {tab === 'domains' && (
            <ItemList
              items={(data.domains ?? []).map((domain) => ({
                id: domain.id,
                to: `/admin/domains`,
                primary: domain.domain,
                secondary: '',
                meta: date(domain.expiry_date),
                badge: status('domain', domain.status),
              }))}
              empty={t('Alan adı yok')}
            />
          )}

          {tab === 'invoices' && (
            <ItemList
              items={(data.invoices ?? []).map((invoice) => ({
                id: invoice.id,
                to: `/admin/invoices/${invoice.id}`,
                primary: invoice.number,
                secondary: date(invoice.invoice_date),
                meta: money(invoice.total, invoice.currency),
                badge: status('invoice', invoice.status),
              }))}
              empty={t('Fatura yok')}
            />
          )}

          {tab === 'tickets' && (
            <ItemList
              items={(data.tickets ?? []).map((ticket) => ({
                id: ticket.id,
                to: `/admin/tickets/${ticket.id}`,
                primary: ticket.subject,
                secondary: ticket.number,
                meta: date(ticket.last_reply),
                badge: status('ticket', ticket.status),
              }))}
              empty={t('Destek talebi yok')}
            />
          )}
        </Card>
      </div>

      <CreditModal
        open={creditOpen}
        onClose={() => setCreditOpen(false)}
        clientId={Number(id)}
        onDone={() => void queryClient.invalidateQueries({ queryKey: ['admin', 'client', id] })}
      />
      <NoteModal
        open={noteOpen}
        onClose={() => setNoteOpen(false)}
        clientId={Number(id)}
        onDone={() => void queryClient.invalidateQueries({ queryKey: ['admin', 'client', id] })}
      />
      <Modal
        open={passwordOpen}
        onClose={() => setPasswordOpen(false)}
        title={t('Müşteri şifresini değiştir')}
        description={t('Yeni şifreyi müşteriye güvenli bir kanaldan iletin; sistem e-posta göndermez.')}
        footer={
          <>
            <Button variant="ghost" onClick={() => setPasswordOpen(false)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={resetPassword.isPending}
              disabled={newPassword.length < 8}
              onClick={() => resetPassword.mutate()}
            >
              {t('Değiştir')}</Button>
          </>
        }
      >
        <Field label={t('Yeni şifre')} htmlFor="client-password" required hint={t('En az 8 karakter.')}>
          <Input
            id="client-password"
            type="text"
            autoComplete="off"
            value={newPassword}
            onChange={(event) => setNewPassword(event.target.value)}
          />
        </Field>
      </Modal>

    </>
  )
}

function Row({ label, value, emphasis }: { label: string; value: string; emphasis?: boolean }) {
  return (
    <div className="flex items-start justify-between gap-3">
      <dt className="muted-text text-sm">{label}</dt>
      <dd className={emphasis ? 'text-sm font-semibold text-[var(--success)]' : 'text-right text-sm'}>
        {value}
      </dd>
    </div>
  )
}

function SummaryTile({ label, value }: { label: string; value: string | number }) {
  return (
    <div className="rounded-lg border border-[var(--border)] p-4">
      <p className="data-label">{label}</p>
      <p className="tabular mt-1 text-xl font-semibold">{value}</p>
    </div>
  )
}

function ItemList({
  items,
  empty,
}: {
  items: {
    id: number
    to: string
    primary: string
    secondary: string
    meta: string
    badge: { label: string; tone: 'neutral' | 'success' | 'warning' | 'danger' | 'info' | 'brand' }
  }[]
  empty: string
}) {
  if (items.length === 0) {
    return (
      <CardBody>
        <p className="muted-text text-sm">{empty}</p>
      </CardBody>
    )
  }
  return (
    <ul className="divide-y divide-[var(--border)]">
      {items.map((item) => (
        <li key={item.id}>
          <Link
            to={item.to}
            className="flex items-center gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
          >
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium">{item.primary}</p>
              {item.secondary && <p className="muted-text truncate text-xs">{item.secondary}</p>}
            </div>
            <span className="muted-text tabular hidden text-sm sm:inline">{item.meta}</span>
            <Badge tone={item.badge.tone}>{item.badge.label}</Badge>
          </Link>
        </li>
      ))}
    </ul>
  )
}

function CreditModal({
  open, onClose, clientId, onDone,
}: {
  open: boolean
  onClose: () => void
  clientId: number
  onDone: () => void
}) {
  const toast = useToast()
  const [amount, setAmount] = useState('')
  const [description, setDescription] = useState('')

  const mutation = useMutation({
    mutationFn: () => api.post(`/admin/clients/${clientId}/credit`, { amount, description }),
    onSuccess: () => {
      toast.success(t('Bakiye güncellendi'))
      setAmount('')
      setDescription('')
      onClose()
      onDone()
    },
    onError: (error) =>
      toast.error(t('İşlem başarısız'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={t('Bakiye hareketi')}
      description={t('Negatif değer girerek bakiye düşebilirsiniz.')}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            {t('Vazgeç')}</Button>
          <Button onClick={() => mutation.mutate()} loading={mutation.isPending} disabled={!amount || !description}>
            {t('Uygula')}</Button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label={t('Tutar')} htmlFor="credit-amount" required>
          <Input
            id="credit-amount"
            inputMode="decimal"
            value={amount}
            placeholder="100.00"
            onChange={(event) => setAmount(event.target.value)}
          />
        </Field>
        <Field label={t('Açıklama')} htmlFor="credit-desc" required>
          <Input
            id="credit-desc"
            value={description}
            placeholder={t('Kampanya bakiyesi')}
            onChange={(event) => setDescription(event.target.value)}
          />
        </Field>
      </div>
    </Modal>
  )
}

function NoteModal({
  open, onClose, clientId, onDone,
}: {
  open: boolean
  onClose: () => void
  clientId: number
  onDone: () => void
}) {
  const toast = useToast()
  const [note, setNote] = useState('')

  const mutation = useMutation({
    mutationFn: () => api.post(`/admin/clients/${clientId}/notes`, { note, sticky: false }),
    onSuccess: () => {
      toast.success(t('Not eklendi'))
      setNote('')
      onClose()
      onDone()
    },
  })

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={t('Müşteri notu')}
      description={t('Notlar sadece personel tarafından görülür.')}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            {t('Vazgeç')}</Button>
          <Button onClick={() => mutation.mutate()} loading={mutation.isPending} disabled={note.length < 2}>
            {t('Kaydet')}</Button>
        </>
      }
    >
      <Field label={t('Not')} htmlFor="note" required>
        <Textarea id="note" rows={5} value={note} onChange={(event) => setNote(event.target.value)} />
      </Field>
    </Modal>
  )
}

export { KeyRound, Trash2 }
