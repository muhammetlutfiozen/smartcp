import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { relative } from '@/lib/format'
import { status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import {
  Badge, Button, Card, Field, Input, Modal, Select, Textarea, useToast,
} from '@/components/ui'
import { FileUpload, type UploadedAttachment } from '@/components/FileUpload'
import { t } from '@/i18n'

interface Ticket {
  id: number
  number: string
  subject: string
  status: string
  priority: string
  last_reply: string
  department?: { name: string }
}

interface Department {
  id: number
  name: string
  description: string
}

export default function ClientTickets() {
  const navigate = useNavigate()
  const state = useListState('-last_reply')
  const [open, setOpen] = useState(false)
  const { rows, meta, loading } = useList<Ticket>('client-tickets', '/client/tickets', state)

  const columns: Column<Ticket>[] = [
    {
      key: 'subject',
      header: t('Konu'),
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate font-medium">{row.subject}</p>
          <p className="muted-text font-mono text-xs">{row.number}</p>
        </div>
      ),
    },
    {
      key: 'department',
      header: t('Departman'),
      render: (row) => <span className="text-sm">{row.department?.name ?? '—'}</span>,
    },
    {
      key: 'priority',
      header: t('Öncelik'),
      render: (row) => {
        const info = status('priority', row.priority)
        return <Badge tone={info.tone}>{info.label}</Badge>
      },
    },
    {
      key: 'last_reply',
      header: t('Son yanıt'),
      sortable: true,
      align: 'right',
      render: (row) => <span className="muted-text text-sm">{relative(row.last_reply)}</span>,
    },
    {
      key: 'status',
      header: t('Durum'),
      align: 'right',
      render: (row) => {
        const info = status('ticket', row.status)
        return (
          <Badge tone={info.tone} dot>
            {info.label}
          </Badge>
        )
      },
    },
  ]

  return (
    <>
      <PageHeader
        title={t('Destek Taleplerim')}
        description={t('Ekibimizle yazışmalarınız.')}
        actions={
          <Button onClick={() => setOpen(true)}>
            <Plus className="size-4" />
            {t('Yeni talep')}</Button>
        }
      />

      <Card>
        <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
          <div className="min-w-[14rem] flex-1">
            <label htmlFor="ticket-search" className="sr-only">
              {t('Talep ara')}</label>
            <Input
              id="ticket-search"
              type="search"
              placeholder={t('Konu veya numara ara…')}
              value={state.search}
              onChange={(event) => state.setSearch(event.target.value)}
            />
          </div>
          <div className="w-44">
            <label htmlFor="ticket-status" className="sr-only">
              {t('Duruma göre filtrele')}</label>
            <Select
              id="ticket-status"
              value={state.filters.status ?? ''}
              onChange={(event) => state.setFilter('status', event.target.value)}
            >
              <option value="">{t('Tüm talepler')}</option>
              <option value="open">{t('Sadece açık olanlar')}</option>
              <option value="answered">{t('Yanıtlandı')}</option>
              <option value="closed">{t('Kapalı')}</option>
            </Select>
          </div>
        </div>

        <DataTable
          columns={columns}
          rows={rows}
          loading={loading}
          meta={meta}
          onPageChange={state.setPage}
          sort={state.sort}
          onSortChange={state.setSort}
          rowKey={(row) => row.id}
          onRowClick={(row) => navigate(`/panel/tickets/${row.id}`)}
          empty={{
            title: t('Destek talebiniz yok'),
            description: t('Bir sorunuz olduğunda yeni talep açabilirsiniz.'),
            action: <Button onClick={() => setOpen(true)}>{t('Yeni talep aç')}</Button>,
          }}
        />
      </Card>

      <NewTicketModal open={open} onClose={() => setOpen(false)} />
    </>
  )
}

function NewTicketModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const toast = useToast()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [form, setForm] = useState({
    department_id: '',
    subject: '',
    message: '',
    priority: 'medium',
  })

  const { data: departments } = useQuery({
    queryKey: ['support', 'departments'],
    queryFn: () => fetchData<Department[]>('/support/departments'),
    enabled: open,
  })

  const [attachments, setAttachments] = useState<UploadedAttachment[]>([])

  const create = useMutation({
    mutationFn: () =>
      api.post<{ id: number }>('/client/tickets', {
        department_id: Number(form.department_id),
        subject: form.subject,
        message: form.message,
        priority: form.priority,
        attachment_ids: attachments.map((item) => item.id),
      }),
    onSuccess: ({ data }) => {
      toast.success(t('Talebiniz oluşturuldu'), t('Ekibimiz en kısa sürede dönüş yapacak.'))
      void queryClient.invalidateQueries({ queryKey: ['client-tickets'] })
      setAttachments([])
      onClose()
      navigate(`/panel/tickets/${data.id}`)
    },
    onError: (error) =>
      toast.error(t('Talep oluşturulamadı'), error instanceof ApiError ? error.message : ''),
  })

  const valid = form.department_id && form.subject.trim().length > 3 && form.message.trim().length > 10

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={t('Yeni destek talebi')}
      description={t('Sorununuzu olabildiğince ayrıntılı anlatın.')}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            {t('Vazgeç')}</Button>
          <Button disabled={!valid} loading={create.isPending} onClick={() => create.mutate()}>
            {t('Talebi gönder')}</Button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label={t('Departman')} htmlFor="department" required>
          <Select
            id="department"
            required
            value={form.department_id}
            onChange={(event) => setForm({ ...form, department_id: event.target.value })}
          >
            <option value="">{t('Seçiniz…')}</option>
            {departments?.map((department) => (
              <option key={department.id} value={department.id}>
                {department.name}
              </option>
            ))}
          </Select>
        </Field>

        <Field label={t('Konu')} htmlFor="subject" required>
          <Input
            id="subject"
            required
            value={form.subject}
            onChange={(event) => setForm({ ...form, subject: event.target.value })}
          />
        </Field>

        <Field label={t('Öncelik')} htmlFor="priority">
          <Select
            id="priority"
            value={form.priority}
            onChange={(event) => setForm({ ...form, priority: event.target.value })}
          >
            <option value="low">{t('Düşük')}</option>
            <option value="medium">{t('Orta')}</option>
            <option value="high">{t('Yüksek')}</option>
          </Select>
        </Field>

        <Field label={t('Mesajınız')} htmlFor="message" required>
          <Textarea
            id="message"
            rows={7}
            required
            value={form.message}
            onChange={(event) => setForm({ ...form, message: event.target.value })}
          />
        </Field>

        <FileUpload id="ticket-files" attachments={attachments} onChange={setAttachments} />
      </div>
    </Modal>
  )
}
