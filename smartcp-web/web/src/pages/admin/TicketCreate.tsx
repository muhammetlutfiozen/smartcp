import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Send } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { t } from '@/i18n'
import { PageHeader } from '@/layouts/Shell'
import { ClientPicker } from '@/components/ClientPicker'
import { Button, Card, CardBody, Field, Input, Select, Textarea, useToast } from '@/components/ui'

interface Department { id: number; name: string }

/** TicketCreate opens a ticket on a customer's behalf — after a phone call,
 *  or to record an issue staff noticed first. */
export default function AdminTicketCreate() {
  const toast = useToast()
  const navigate = useNavigate()
  const [clientId, setClientId] = useState(0)
  const [form, setForm] = useState({ department_id: 0, subject: '', message: '', priority: 'medium' })

  const { data: departments } = useQuery({
    queryKey: ['admin', 'ticket-departments'],
    queryFn: () => fetchData<Department[]>('/admin/ticket-departments'),
  })

  const open = useMutation({
    mutationFn: () => api.post<{ id: number; number: string }>('/admin/tickets', { client_id: clientId, ...form }),
    onSuccess: (result) => {
      toast.success(t('Talep açıldı'), result.data.number)
      navigate(`/admin/tickets/${result.data.id}`)
    },
    onError: (error) => toast.error(t('Talep açılamadı'), error instanceof ApiError ? error.message : ''),
  })

  const ready = clientId > 0 && form.department_id > 0 && form.subject.trim() !== '' && form.message.trim() !== ''

  return (
    <>
      <PageHeader title={t('Yeni Destek Talebi Aç')} description={t('Müşteri adına talep açın; müşteri e-postayla ve panel bildirimiyle haberdar edilir.')} />
      <Card>
        <CardBody className="max-w-3xl space-y-4">
          <Field label={t('Müşteri')} required><ClientPicker value={clientId} onChange={setClientId} /></Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t('Departman')} required>
              <Select value={form.department_id} onChange={(event) => setForm({ ...form, department_id: Number(event.target.value) })}>
                <option value={0}>{t('Seçin')}</option>
                {(departments ?? []).map((department) => <option key={department.id} value={department.id}>{department.name}</option>)}
              </Select>
            </Field>
            <Field label={t('Öncelik')}>
              <Select value={form.priority} onChange={(event) => setForm({ ...form, priority: event.target.value })}>
                <option value="low">{t('Düşük')}</option>
                <option value="medium">{t('Orta')}</option>
                <option value="high">{t('Yüksek')}</option>
              </Select>
            </Field>
          </div>
          <Field label={t('Konu')} required><Input value={form.subject} onChange={(event) => setForm({ ...form, subject: event.target.value })} /></Field>
          <Field label={t('Mesaj')} required><Textarea rows={8} value={form.message} onChange={(event) => setForm({ ...form, message: event.target.value })} /></Field>
          <Button disabled={!ready} loading={open.isPending} onClick={() => open.mutate()}><Send className="size-4" /> {t('Talebi aç')}</Button>
        </CardBody>
      </Card>
    </>
  )
}
