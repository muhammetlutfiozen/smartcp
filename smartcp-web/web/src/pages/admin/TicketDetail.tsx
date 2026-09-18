import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Merge, Send, StickyNote, User } from 'lucide-react'
import { AttachmentList, type Attachment } from '@/components/AttachmentList'
import { FileUpload, type UploadedAttachment } from '@/components/FileUpload'
import { api, fetchData, ApiError } from '@/lib/api'
import { dateTime, initials } from '@/lib/format'
import { status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { cn } from '@/lib/cn'
import { useAuth } from '@/hooks/useAuth'
import {
  Badge, Button, Card, CardBody, CardHeader, Checkbox, Field, Input, LoadingBlock,
  Modal, Select, Textarea, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

interface TicketResponse {
  ticket: {
    id: number
    number: string
    subject: string
    message: string
    status: string
    priority: string
    created_at: string
    client_id: number | null
    assigned_to: number | null
    department_id: number
    client?: { first_name: string; last_name: string; company_name: string; email: string }
    department?: { name: string }
    attachments?: Attachment[] | null
    replies: {
      id: number
      name: string
      message: string
      date: string
      admin_id: number | null
      internal: boolean
      attachments?: Attachment[] | null
    }[]
  }
  notes: { id: number; message: string; date: string }[]
}

export default function AdminTicketDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const [message, setMessage] = useState('')
  const [internal, setInternal] = useState(false)
  const [closeAfter, setCloseAfter] = useState(false)
  const [note, setNote] = useState('')
  const [mergeOpen, setMergeOpen] = useState(false)
  const [mergeTarget, setMergeTarget] = useState('')
  const [replyFiles, setReplyFiles] = useState<UploadedAttachment[]>([])

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'ticket', id],
    queryFn: () => fetchData<TicketResponse>(`/admin/tickets/${id}`),
    enabled: !!id,
    refetchInterval: 45_000,
  })

  const { data: staff } = useQuery({
    queryKey: ['admin', 'staff-list'],
    queryFn: async () => {
      const envelope = await api.get<{ id: number; first_name: string; last_name: string }[]>(
        '/admin/staff',
        { per_page: 100 },
      )
      return envelope.data
    },
    enabled: can('staff.view'),
  })

  const { data: replies } = useQuery({
    queryKey: ['admin', 'predefined-replies'],
    queryFn: async () => {
      const envelope = await api.get<{ id: number; name: string; reply: string }[]>(
        '/admin/predefined-replies',
        { per_page: 100 },
      )
      return envelope.data
    },
  })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['admin', 'ticket', id] })

  const reply = useMutation({
    mutationFn: () =>
      api.post(`/admin/tickets/${id}/reply`, {
        message,
        internal,
        close_ticket: closeAfter,
        attachment_ids: replyFiles.map((file) => file.id),
      }),
    onSuccess: () => {
      setMessage('')
      setInternal(false)
      setCloseAfter(false)
      setReplyFiles([])
      void invalidate()
    },
    onError: (error) =>
      toast.error(t('Gönderilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const update = useMutation({
    mutationFn: (payload: Record<string, unknown>) => api.put(`/admin/tickets/${id}`, payload),
    onSuccess: () => {
      toast.success(t('Talep güncellendi'))
      void invalidate()
    },
  })

  const addNote = useMutation({
    mutationFn: () => api.post(`/admin/tickets/${id}/notes`, { message: note }),
    onSuccess: () => {
      setNote('')
      void invalidate()
    },
  })

  // Merging folds this ticket's replies into the target and closes it, which is
  // how duplicate reports from the same customer are cleaned up.
  const merge = useMutation({
    mutationFn: () => api.post(`/admin/tickets/${id}/merge`, { target_id: Number(mergeTarget) }),
    onSuccess: () => {
      toast.success(t('Talepler birleştirildi'))
      setMergeOpen(false)
      setMergeTarget('')
      void invalidate()
    },
    onError: (error) =>
      toast.error(t('Birleştirilemedi'), error instanceof ApiError ? error.message : ''),
  })

  if (isLoading || !data) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const { ticket } = data
  const info = status('ticket', ticket.status)
  const clientName =
    ticket.client?.company_name ||
    `${ticket.client?.first_name ?? ''} ${ticket.client?.last_name ?? ''}`.trim()

  return (
    <>
      <PageHeader
        title={ticket.subject}
        description={`${ticket.number} · ${ticket.department?.name ?? ''}`}
        breadcrumb={
          <Link to="/admin/tickets" className="hover:underline">
            {t('← Destek')}</Link>
        }
        actions={
          <>
            <Badge tone={info.tone} dot>
              {info.label}
            </Badge>
            {can('tickets.manage') && (
              <Button variant="outline" size="sm" onClick={() => setMergeOpen(true)}>
                <Merge className="size-4" />
                {t('Birleştir')}</Button>
            )}
          </>
        }
      />

      <Modal
        open={mergeOpen}
        onClose={() => setMergeOpen(false)}
        title={t('Talebi birleştir')}
        description={t('Bu talebin yanıtları hedef talebe taşınır ve bu talep kapatılır.')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setMergeOpen(false)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={merge.isPending}
              disabled={!mergeTarget}
              onClick={() => merge.mutate()}
            >
              {t('Birleştir')}</Button>
          </div>
        }
      >
        <Field
          label={t('Hedef talep numarası')}
          htmlFor="merge-target"
          required
          hint={t('Yanıtların taşınacağı talebin kayıt numarası (id).')}
        >
          <Input
            id="merge-target"
            type="number"
            value={mergeTarget}
            onChange={(event) => setMergeTarget(event.target.value)}
          />
        </Field>
      </Modal>

      <div className="grid gap-6 lg:grid-cols-[1fr_20rem]">
        <div className="space-y-4">
          <Message
            author={clientName || ticket.client?.email || t('Misafir')}
            body={ticket.message}
            at={ticket.created_at}
            kind="client"
            attachments={ticket.attachments}
          />
          {(ticket.replies ?? []).map((item) => (
            <Message
              key={item.id}
              author={item.name || (item.admin_id ? t('Personel') : clientName)}
              body={item.message}
              at={item.date}
              kind={item.internal ? 'internal' : item.admin_id ? 'staff' : 'client'}
              attachments={item.attachments}
            />
          ))}

          {can('tickets.reply') && (
            <Card>
              <CardHeader
                title={t('Yanıt yaz')}
                action={
                  replies && replies.length > 0 ? (
                    <Select
                      aria-label={t('Hazır yanıt ekle')}
                      className="h-9 w-52"
                      value=""
                      onChange={(event) => {
                        const found = replies.find((r) => String(r.id) === event.target.value)
                        if (found) setMessage((current) => current + found.reply)
                      }}
                    >
                      <option value="">{t('Hazır yanıt ekle…')}</option>
                      {replies.map((item) => (
                        <option key={item.id} value={item.id}>
                          {item.name}
                        </option>
                      ))}
                    </Select>
                  ) : undefined
                }
              />
              <CardBody className="space-y-3">
                <label htmlFor="admin-reply" className="sr-only">
                  {t('Yanıtınız')}</label>
                <Textarea
                  id="admin-reply"
                  rows={6}
                  value={message}
                  onChange={(event) => setMessage(event.target.value)}
                  placeholder={t('Müşteriye yanıtınızı yazın…')}
                />
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="flex flex-wrap gap-4">
                    <Checkbox
                      label={t('Dahili not')}
                      description={t('Müşteriye gösterilmez')}
                      checked={internal}
                      onChange={(event) => setInternal(event.target.checked)}
                    />
                    <Checkbox
                      label={t('Yanıtladıktan sonra kapat')}
                      checked={closeAfter}
                      onChange={(event) => setCloseAfter(event.target.checked)}
                    />
                    <FileUpload
                      id="admin-reply-files"
                      scope="admin"
                      attachments={replyFiles}
                      onChange={setReplyFiles}
                    />
                  </div>
                  <Button
                    loading={reply.isPending}
                    disabled={message.trim().length < 2}
                    onClick={() => reply.mutate()}
                  >
                    <Send className="size-4" />
                    {t('Gönder')}</Button>
                </div>
              </CardBody>
            </Card>
          )}
        </div>

        <div className="space-y-6">
          <Card>
            <CardHeader title={t('Talep bilgileri')} />
            <CardBody className="space-y-4">
              {ticket.client_id && (
                <Link
                  to={`/admin/clients/${ticket.client_id}`}
                  className="flex items-center gap-2 text-sm text-[var(--primary)] hover:underline"
                >
                  <User className="size-4" />
                  {clientName}
                </Link>
              )}

              {can('tickets.manage') && (
                <>
                  <Field label={t('Durum')} htmlFor="tkt-status-select">
                    <Select
                      id="tkt-status-select"
                      value={ticket.status}
                      onChange={(event) => update.mutate({ status: event.target.value })}
                    >
                      <option value="open">{t('Açık')}</option>
                      <option value="answered">{t('Yanıtlandı')}</option>
                      <option value="customer_reply">{t('Müşteri yanıtı')}</option>
                      <option value="in_progress">{t('İşlemde')}</option>
                      <option value="on_hold">{t('Beklemede')}</option>
                      <option value="closed">{t('Kapalı')}</option>
                    </Select>
                  </Field>

                  <Field label={t('Öncelik')} htmlFor="tkt-priority">
                    <Select
                      id="tkt-priority"
                      value={ticket.priority}
                      onChange={(event) => update.mutate({ priority: event.target.value })}
                    >
                      <option value="low">{t('Düşük')}</option>
                      <option value="medium">{t('Orta')}</option>
                      <option value="high">{t('Yüksek')}</option>
                    </Select>
                  </Field>

                  {staff && (
                    <Field label={t('Atanan personel')} htmlFor="tkt-assignee">
                      <Select
                        id="tkt-assignee"
                        value={ticket.assigned_to ?? ''}
                        onChange={(event) =>
                          update.mutate({
                            assigned_to: event.target.value ? Number(event.target.value) : null,
                          })
                        }
                      >
                        <option value="">{t('Atanmamış')}</option>
                        {staff.map((member) => (
                          <option key={member.id} value={member.id}>
                            {member.first_name} {member.last_name}
                          </option>
                        ))}
                      </Select>
                    </Field>
                  )}
                </>
              )}
            </CardBody>
          </Card>

          <Card>
            <CardHeader title={t('Dahili notlar')} />
            <CardBody className="space-y-3">
              {data.notes.length === 0 && (
                <p className="muted-text text-sm">{t('Not yok.')}</p>
              )}
              {(data.notes ?? []).map((item) => (
                <div key={item.id} className="rounded-lg bg-[var(--muted)] p-3">
                  <p className="text-sm whitespace-pre-line">{item.message}</p>
                  <p className="muted-text mt-1 text-xs">{dateTime(item.date)}</p>
                </div>
              ))}
              <label htmlFor="ticket-note" className="sr-only">
                {t('Yeni dahili not')}</label>
              <Textarea
                id="ticket-note"
                rows={3}
                value={note}
                placeholder={t('Ekip için not…')}
                onChange={(event) => setNote(event.target.value)}
              />
              <Button
                variant="outline"
                size="sm"
                className="w-full justify-center"
                disabled={note.trim().length < 2}
                loading={addNote.isPending}
                onClick={() => addNote.mutate()}
              >
                <StickyNote className="size-4" />
                {t('Not ekle')}</Button>
            </CardBody>
          </Card>
        </div>
      </div>
    </>
  )
}

function Message({
  author, body, at, kind, attachments,
}: {
  author: string
  body: string
  at: string
  kind: 'client' | 'staff' | 'internal'
  attachments?: Attachment[] | null
}) {
  return (
    <article
      className={cn(
        'surface overflow-hidden',
        kind === 'staff' && 'border-l-4 border-l-[var(--primary)]',
        kind === 'internal' && 'border-l-4 border-l-[var(--warning)] bg-[var(--warning-bg)]',
      )}
    >
      <header className="flex items-center gap-3 border-b border-[var(--border)] px-5 py-3">
        <span className="flex size-8 items-center justify-center rounded-full bg-[var(--muted)] text-xs font-semibold">
          {initials(author)}
        </span>
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium">{author}</p>
          <p className="muted-text text-xs">{dateTime(at)}</p>
        </div>
        {kind === 'internal' && <Badge tone="warning">{t('Dahili not')}</Badge>}
        {kind === 'staff' && <Badge tone="info">{t('Personel')}</Badge>}
      </header>
      <div className="px-5 py-4 text-sm leading-relaxed whitespace-pre-line">{body}</div>
      <AttachmentList attachments={attachments} scope="admin" />
    </article>
  )
}
