import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Send, CheckCircle2, Star } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { dateTime, initials } from '@/lib/format'
import { status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { cn } from '@/lib/cn'
import {
  Badge, Button, Card, CardBody, CardHeader, LoadingBlock, Textarea, useToast,
} from '@/components/ui'
import { FileUpload, type UploadedAttachment } from '@/components/FileUpload'
import { AttachmentList, type Attachment } from '@/components/AttachmentList'

interface Ticket {
  id: number
  number: string
  subject: string
  message: string
  status: string
  priority: string
  created_at: string
  rating: number
  department?: { name: string }
  attachments?: Attachment[] | null
  replies: {
    id: number
    name: string
    message: string
    date: string
    admin_id: number | null
    attachments?: Attachment[] | null
  }[]
}

export default function ClientTicketDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [message, setMessage] = useState('')
  const [attachments, setAttachments] = useState<UploadedAttachment[]>([])

  const { data: ticket, isLoading } = useQuery({
    queryKey: ['client', 'ticket', id],
    queryFn: () => fetchData<Ticket>(`/client/tickets/${id}`),
    enabled: !!id,
    // Staff replies should appear without the customer refreshing.
    refetchInterval: 45_000,
  })

  const reply = useMutation({
    mutationFn: () =>
      api.post(`/client/tickets/${id}/reply`, {
        message,
        attachment_ids: attachments.map((item) => item.id),
      }),
    onSuccess: () => {
      setMessage('')
      setAttachments([])
      void queryClient.invalidateQueries({ queryKey: ['client', 'ticket', id] })
    },
    onError: (error) =>
      toast.error('Yanıt gönderilemedi', error instanceof ApiError ? error.message : ''),
  })

  const close = useMutation({
    mutationFn: () => api.post(`/client/tickets/${id}/close`),
    onSuccess: () => {
      toast.success('Talep kapatıldı')
      void queryClient.invalidateQueries({ queryKey: ['client', 'ticket', id] })
    },
  })

  const rate = useMutation({
    mutationFn: (value: number) => api.post(`/client/tickets/${id}/rate`, { rating: value, feedback: '' }),
    onSuccess: () => {
      toast.success('Değerlendirmeniz için teşekkürler')
      void queryClient.invalidateQueries({ queryKey: ['client', 'ticket', id] })
    },
  })

  if (isLoading || !ticket) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const info = status('ticket', ticket.status)
  const closed = ticket.status === 'closed'

  return (
    <>
      <PageHeader
        title={ticket.subject}
        description={`${ticket.number} · ${ticket.department?.name ?? ''}`}
        breadcrumb={
          <Link to="/panel/tickets" className="hover:underline">
            ← Destek Taleplerim
          </Link>
        }
        actions={
          <>
            <Badge tone={info.tone} dot>
              {info.label}
            </Badge>
            {!closed && (
              <Button variant="outline" onClick={() => close.mutate()} loading={close.isPending}>
                <CheckCircle2 className="size-4" />
                Talebi kapat
              </Button>
            )}
          </>
        }
      />

      <div className="space-y-4">
        <Message
          author={'Siz'}
          body={ticket.message}
          at={ticket.created_at}
          fromStaff={false}
          attachments={ticket.attachments}
        />
        {(ticket.replies ?? []).map((item) => (
          <Message
            key={item.id}
            author={item.admin_id ? item.name || 'Destek Ekibi' : 'Siz'}
            body={item.message}
            at={item.date}
            fromStaff={!!item.admin_id}
            attachments={item.attachments}
          />
        ))}
      </div>

      {closed ? (
        <Card className="mt-6">
          <CardHeader title="Bu talep kapatıldı" />
          <CardBody className="space-y-4">
            {ticket.rating > 0 ? (
              <p className="text-sm">
                Değerlendirmeniz: <strong>{ticket.rating}/5</strong> — teşekkür ederiz.
              </p>
            ) : (
              <>
                <p className="muted-text text-sm">Aldığınız desteği değerlendirin:</p>
                <div className="flex gap-1">
                  {[1, 2, 3, 4, 5].map((value) => (
                    <button
                      key={value}
                      onClick={() => rate.mutate(value)}
                      aria-label={`${value} yıldız ver`}
                      className="rounded p-1 transition-transform hover:scale-110"
                    >
                      <Star className="size-6 text-[var(--accent)]" />
                    </button>
                  ))}
                </div>
              </>
            )}
          </CardBody>
        </Card>
      ) : (
        <Card className="mt-6">
          <CardHeader title="Yanıt yaz" />
          <CardBody className="space-y-3">
            <label htmlFor="reply" className="sr-only">
              Yanıtınız
            </label>
            <Textarea
              id="reply"
              rows={5}
              value={message}
              placeholder="Yanıtınızı yazın…"
              onChange={(event) => setMessage(event.target.value)}
            />
            <div className="flex flex-wrap items-center justify-between gap-3">
              <FileUpload
                id="reply-files"
                attachments={attachments}
                onChange={setAttachments}
              />
              <Button
                disabled={message.trim().length < 2}
                loading={reply.isPending}
                onClick={() => reply.mutate()}
              >
                <Send className="size-4" />
                Gönder
              </Button>
            </div>
          </CardBody>
        </Card>
      )}
    </>
  )
}

function Message({
  author,
  body,
  at,
  fromStaff,
  attachments,
}: {
  author: string
  body: string
  at: string
  fromStaff: boolean
  attachments?: Attachment[] | null
}) {
  return (
    <article
      className={cn(
        'surface overflow-hidden',
        fromStaff && 'border-l-4 border-l-[var(--primary)]',
      )}
    >
      <header className="flex items-center gap-3 border-b border-[var(--border)] px-5 py-3">
        <span
          className={cn(
            'flex size-8 items-center justify-center rounded-full text-xs font-semibold',
            fromStaff
              ? 'bg-[var(--info-bg)] text-[var(--primary)]'
              : 'bg-[var(--muted)] text-[var(--muted-fg)]',
          )}
        >
          {initials(author)}
        </span>
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium">{author}</p>
          <p className="muted-text text-xs">{dateTime(at)}</p>
        </div>
        {fromStaff && <Badge tone="info">Destek Ekibi</Badge>}
      </header>
      <div className="px-5 py-4 text-sm leading-relaxed whitespace-pre-line">{body}</div>
      <AttachmentList attachments={attachments} scope="client" />
    </article>
  )
}
