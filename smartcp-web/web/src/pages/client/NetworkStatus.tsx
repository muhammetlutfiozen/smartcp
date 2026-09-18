import { useQuery } from '@tanstack/react-query'
import { Activity, CheckCircle2 } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { Badge, Card, EmptyState, LoadingBlock, type Tone } from '@/components/ui'
import { fetchData } from '@/lib/api'
import { dateTime } from '@/lib/format'
import { t } from '@/i18n'

interface NetworkIssue {
  id: number
  title: string
  type: string
  priority: string
  status: string
  start_date: string
  end_date: string | null
  affected_servers: string[] | null
  description: string
  last_update: string
}

const TYPES: Record<string, string> = {
  outage: 'Kesinti',
  scheduled: t('Planlı Bakım'),
  degraded: t('Yavaşlama'),
}

const STATUSES: Record<string, { label: string; tone: Tone }> = {
  reported: { label: t('Bildirildi'), tone: 'warning' },
  investigating: { label: t('İnceleniyor'), tone: 'warning' },
  in_progress: { label: t('Çalışma Sürüyor'), tone: 'info' },
  resolved: { label: t('Çözüldü'), tone: 'success' },
}

export default function ClientNetworkStatus() {
  const { data, isLoading } = useQuery({
    queryKey: ['network-status'],
    queryFn: () => fetchData<NetworkIssue[]>('/support/network-status'),
    // Incidents change while the page is open, so it refreshes on its own.
    refetchInterval: 60_000,
  })

  const issues = data ?? []
  const active = issues.filter((issue) => issue.status !== 'resolved')

  return (
    <>
      <PageHeader
        title={t('Ağ Durumu')}
        description={t('Devam eden kesintiler ve planlı bakım çalışmaları.')}
      />

      {isLoading ? (
        <LoadingBlock />
      ) : (
        <div className="space-y-3">
          <Card className="flex items-center gap-3 p-5">
            {active.length === 0 ? (
              <>
                <CheckCircle2 className="size-6 text-[var(--success)]" />
                <div>
                  <p className="font-semibold">{t('Tüm sistemler çalışıyor')}</p>
                  <p className="muted-text text-sm">{t('Bilinen bir kesinti bulunmuyor.')}</p>
                </div>
              </>
            ) : (
              <>
                <Activity className="size-6 text-[var(--warning)]" />
                <div>
                  <p className="font-semibold">{active.length} {t('açık kayıt var')}</p>
                  <p className="muted-text text-sm">
                    {t('Ekibimiz konuyla ilgileniyor; güncellemeler aşağıda.')}</p>
                </div>
              </>
            )}
          </Card>

          {issues.length === 0 ? (
            <Card className="p-6">
              <EmptyState
                icon={<Activity className="size-6" />}
                title={t('Son 30 günde kayıt yok')}
                description={t('Geçmiş kesinti bildirimleri burada listelenir.')}
              />
            </Card>
          ) : (
            issues.map((issue) => {
              const status = STATUSES[issue.status] ?? { label: issue.status, tone: 'neutral' }
              return (
                <Card key={issue.id} className="p-5">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div>
                      <h2 className="font-semibold">{issue.title}</h2>
                      <p className="muted-text mt-0.5 text-sm">
                        {TYPES[issue.type] ?? issue.type} {t('· Başlangıç:')}{' '}
                        {dateTime(issue.start_date)}
                        {issue.end_date ? t(' · Bitiş: {0}', { 0: dateTime(issue.end_date) }) : ''}
                      </p>
                    </div>
                    <Badge tone={status.tone}>{status.label}</Badge>
                  </div>

                  {issue.description && (
                    <p className="mt-3 whitespace-pre-line text-sm">{issue.description}</p>
                  )}
                  {issue.last_update && (
                    <div className="mt-3 rounded-lg bg-[var(--surface-2)] p-3">
                      <p className="text-xs font-semibold uppercase tracking-wide">
                        {t('Son güncelleme')}</p>
                      <p className="mt-1 whitespace-pre-line text-sm">{issue.last_update}</p>
                    </div>
                  )}
                  {issue.affected_servers && issue.affected_servers.length > 0 && (
                    <p className="muted-text mt-3 text-xs">
                      {t('Etkilenen sunucular:')}{' '}{issue.affected_servers.join(', ')}
                    </p>
                  )}
                </Card>
              )
            })
          )}
        </div>
      )}
    </>
  )
}
