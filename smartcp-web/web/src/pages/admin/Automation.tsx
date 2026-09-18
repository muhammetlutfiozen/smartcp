import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Play, PlayCircle, CheckCircle2, XCircle } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { dateTime, relative } from '@/lib/format'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { useAuth } from '@/hooks/useAuth'
import { DataTable, type Column } from '@/components/DataTable'
import {
  Badge, Button, Card, CardBody, CardHeader, LoadingBlock, Modal, Tabs, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

interface TaskStatus {
  name: string
  title: string
  schedule: string
  description: string
  last_run?: {
    started_at: string
    finished_at: string | null
    success: boolean
    processed: number
    output: string
    error: string
    duration_ms: number
  }
}

export default function AdminAutomation() {
  const [tab, setTab] = useTabParam('tasks')

  return (
    <>
      <PageHeader
        title={t('Otomasyon')}
        description={t('Faturalama, askıya alma ve senkronizasyon görevleri ile çalışma geçmişi.')}
      />
      <Card className="mb-6">
        <Tabs
          tabs={[
            { id: 'tasks', label: t('Görevler') },
            { id: 'history', label: t('Çalışma geçmişi') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'history' && <RunHistory />}
      </Card>
      {tab === 'tasks' && <TaskGrid />}
    </>
  )
}

interface CronRun {
  id: number
  task: string
  started_at: string
  finished_at: string | null
  success: boolean
  output: string
  error: string
  duration_ms: number
  processed: number
}

/** RunHistory is the audit trail of scheduled task executions. */
function RunHistory() {
  const [detail, setDetail] = useState<CronRun | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'cron-history'],
    queryFn: () => fetchData<CronRun[]>('/cron/history', { limit: 200 }),
  })

  const columns: Column<CronRun>[] = [
    {
      key: 'task',
      header: t('Görev'),
      render: (row) => <span className="font-mono text-sm">{row.task}</span>,
    },
    {
      key: 'started_at',
      header: t('Başlangıç'),
      render: (row) => <span className="tabular text-sm">{dateTime(row.started_at)}</span>,
    },
    {
      key: 'duration_ms',
      header: t('Süre'),
      align: 'right',
      render: (row) => <span className="tabular text-sm">{row.duration_ms} ms</span>,
    },
    {
      key: 'processed',
      header: t('İşlenen'),
      align: 'right',
      render: (row) => <span className="tabular text-sm">{row.processed}</span>,
    },
    {
      key: 'success',
      header: t('Sonuç'),
      align: 'right',
      render: (row) =>
        row.success ? <Badge tone="success">{t('Başarılı')}</Badge> : <Badge tone="danger">{t('Hata')}</Badge>,
    },
  ]

  return (
    <>
      <DataTable
        columns={columns}
        rows={data ?? []}
        loading={isLoading}
        rowKey={(row) => row.id}
        onRowClick={setDetail}
        empty={{
          title: t('Çalışma kaydı yok'),
          description: t('Görevler çalıştıkça geçmiş burada birikir.'),
        }}
        dense
      />

      <Modal
        open={!!detail}
        onClose={() => setDetail(null)}
        title={detail?.task ?? ''}
        description={detail ? dateTime(detail.started_at) : undefined}
        size="lg"
      >
        {detail && (
          <div className="space-y-3 text-sm">
            <p>
              <span className="muted-text">{t('Bitiş:')}</span> {dateTime(detail.finished_at)} ·{' '}
              {detail.duration_ms} {t('ms ·')}{' '}{detail.processed} {t('kayıt')}</p>
            {detail.error && (
              <div>
                <p className="data-label mb-1">{t('Hata')}</p>
                <pre className="overflow-x-auto rounded-lg bg-[var(--danger-bg)] p-3 text-xs text-[var(--danger)]">
                  {detail.error}
                </pre>
              </div>
            )}
            <div>
              <p className="data-label mb-1">{t('Çıktı')}</p>
              <pre className="overflow-x-auto rounded-lg bg-[var(--muted)] p-3 text-xs">
                {detail.output || t('Çıktı yok')}
              </pre>
            </div>
          </div>
        )}
      </Modal>
    </>
  )
}

function TaskGrid() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'cron-status'],
    queryFn: () => fetchData<TaskStatus[]>('/cron/status'),
    refetchInterval: 30_000,
  })

  const run = useMutation({
    mutationFn: (task: string) => api.post(`/cron/trigger/${task}`),
    onSuccess: (result) => {
      toast.success(t('Görev çalıştırıldı'), (result.data as { message?: string })?.message)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'cron-status'] })
    },
    onError: (error) =>
      toast.error(t('Görev başarısız'), error instanceof ApiError ? error.message : ''),
  })

  const runAll = useMutation({
    mutationFn: () => api.post('/cron/trigger'),
    onSuccess: () => {
      toast.success(t('Tüm görevler çalıştırıldı'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'cron-status'] })
    },
    onError: (error) =>
      toast.error(t('Çalıştırılamadı'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      {can('automation.run') && (
        <div className="mb-4 flex justify-end">
          <Button onClick={() => runAll.mutate()} loading={runAll.isPending}>
            <PlayCircle className="size-4" />
            {t('Tümünü çalıştır')}</Button>
        </div>
      )}

      {isLoading ? (
        <Card>
          <LoadingBlock rows={8} />
        </Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {data?.map((task) => (
            <Card key={task.name}>
              <CardHeader
                title={task.title}
                description={task.description}
                action={
                  can('automation.run') && (
                    <Button
                      variant="outline"
                      size="sm"
                      loading={run.isPending}
                      onClick={() => run.mutate(task.name)}
                    >
                      <Play className="size-4" />
                      {t('Çalıştır')}</Button>
                  )
                }
              />
              <CardBody className="space-y-3">
                <div className="flex items-center gap-2">
                  <span className="data-label">{t('Zamanlama')}</span>
                  <code className="rounded bg-[var(--muted)] px-1.5 py-0.5 font-mono text-xs">
                    {task.schedule}
                  </code>
                </div>

                {task.last_run ? (
                  <div className="rounded-lg border border-[var(--border)] p-3">
                    <div className="flex items-center gap-2">
                      {task.last_run.success ? (
                        <CheckCircle2 className="size-4 text-[var(--success)]" />
                      ) : (
                        <XCircle className="size-4 text-[var(--danger)]" />
                      )}
                      <span className="text-sm font-medium">
                        {task.last_run.success ? t('Başarılı') : t('Başarısız')}
                      </span>
                      <Badge tone="neutral">{task.last_run.processed} {t('kayıt')}</Badge>
                      <span className="muted-text ml-auto text-xs">
                        {relative(task.last_run.started_at)}
                      </span>
                    </div>
                    {task.last_run.output && (
                      <p className="muted-text mt-2 text-xs">{task.last_run.output}</p>
                    )}
                    {task.last_run.error && (
                      <p className="mt-2 text-xs text-[var(--danger)]">{task.last_run.error}</p>
                    )}
                    <p className="muted-text mt-1 text-xs">
                      {dateTime(task.last_run.started_at)} · {task.last_run.duration_ms} ms</p>
                  </div>
                ) : (
                  <p className="muted-text text-sm">{t('Henüz çalıştırılmadı.')}</p>
                )}
              </CardBody>
            </Card>
          ))}
        </div>
      )}
    </>
  )
}
