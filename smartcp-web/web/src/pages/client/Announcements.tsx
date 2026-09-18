import { Megaphone } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { Card, EmptyState, LoadingBlock } from '@/components/ui'
import { useList, useListState } from '@/hooks/useList'
import { Pagination } from '@/components/DataTable'
import { date } from '@/lib/format'
import { t } from '@/i18n'

interface Announcement {
  id: number
  title: string
  slug: string
  body: string
  date: string
}

export default function ClientAnnouncements() {
  const state = useListState('-date')
  const { rows, meta, loading } = useList<Announcement>(
    'announcements-public',
    '/support/announcements',
    state,
    10,
  )

  return (
    <>
      <PageHeader title={t('Duyurular')} description={t('Hizmetlerimizle ilgili haberler.')} />

      {loading ? (
        <LoadingBlock />
      ) : rows.length === 0 ? (
        <Card className="p-6">
          <EmptyState
            icon={<Megaphone className="size-6" />}
            title={t('Henüz duyuru yok')}
            description={t('Yeni bir duyuru yayımlandığında burada görünecek.')}
          />
        </Card>
      ) : (
        <div className="space-y-3">
          {rows.map((item) => (
            <Card key={item.id} className="p-5">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <h2 className="text-base font-semibold">{item.title}</h2>
                <span className="muted-text tabular text-xs">{date(item.date)}</span>
              </div>
              {/* Announcement bodies are staff-authored HTML. */}
              <iframe
                title={item.title}
                srcDoc={frame(item.body)}
                sandbox=""
                className="mt-3 h-56 w-full rounded-lg border border-[var(--border)] bg-white"
              />
            </Card>
          ))}

          {meta && meta.total_pages > 1 && (
            <Card>
              <Pagination meta={meta} onChange={state.setPage} />
            </Card>
          )}
        </div>
      )}
    </>
  )
}

function frame(body: string): string {
  return `<!doctype html><meta charset="utf-8">
<style>
  body { font: 15px/1.65 Inter, system-ui, sans-serif; color:#0f172a; margin:16px; }
  img { max-width:100%; height:auto; }
  a { color:#2563EB; }
</style>
${body}`
}
