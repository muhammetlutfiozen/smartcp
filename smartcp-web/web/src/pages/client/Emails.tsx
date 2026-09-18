import { useState } from 'react'
import { Mail } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Modal } from '@/components/ui'
import { dateTime } from '@/lib/format'
import { t } from '@/i18n'

interface EmailLog {
  id: number
  subject: string
  body: string
  to: string
  date: string
  status: string
}

export default function ClientEmails() {
  const state = useListState('-date')
  const [selected, setSelected] = useState<EmailLog | null>(null)
  const { rows, meta, loading } = useList<EmailLog>('client-emails', '/client/emails', state)

  const columns: Column<EmailLog>[] = [
    {
      key: 'subject',
      header: t('Konu'),
      render: (row) => <span className="font-medium">{row.subject}</span>,
    },
    {
      key: 'date',
      header: t('Gönderim'),
      align: 'right',
      render: (row) => <span className="tabular text-sm">{dateTime(row.date)}</span>,
    },
    {
      key: 'status',
      header: t('Durum'),
      align: 'right',
      render: (row) => (
        <Badge tone={row.status === 'sent' ? 'success' : 'danger'}>
          {row.status === 'sent' ? t('Gönderildi') : t('Başarısız')}
        </Badge>
      ),
    },
  ]

  return (
    <>
      <PageHeader
        title={t('E-posta Geçmişi')}
        description={t('Size gönderdiğimiz tüm bildirimler.')}
      />
      <Card>
        <DataTable
          columns={columns}
          rows={rows}
          loading={loading}
          meta={meta}
          onPageChange={state.setPage}
          rowKey={(row) => row.id}
          onRowClick={setSelected}
          empty={{ title: t('E-posta kaydı yok') }}
        />
      </Card>

      <Modal
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected?.subject ?? ''}
        description={selected ? `${selected.to} · ${dateTime(selected.date)}` : undefined}
        size="lg"
      >
        {selected && (
          <div className="space-y-3">
            <div className="muted-text flex items-center gap-2 text-sm">
              <Mail className="size-4" />
              {selected.to}
            </div>
            {/* The body is our own generated template, rendered read-only. */}
            <iframe
              title={t('E-posta içeriği')}
              srcDoc={selected.body}
              sandbox=""
              className="h-[60vh] w-full rounded-lg border border-[var(--border)] bg-white"
            />
          </div>
        )}
      </Modal>
    </>
  )
}
