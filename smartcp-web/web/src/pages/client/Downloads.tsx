import { useState } from 'react'
import { Download as DownloadIcon, ExternalLink, FileDown, Search } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import { Badge, Button, Card, EmptyState, Input, LoadingBlock, useToast } from '@/components/ui'
import { Pagination } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { ApiError, api, download } from '@/lib/api'
import { t } from '@/i18n'

interface DownloadItem {
  id: number
  title: string
  description: string
  type: string
  size: number
  clients_only: boolean
  download_count: number
}

export default function ClientDownloads() {
  const state = useListState('title')
  const toast = useToast()
  const [busy, setBusy] = useState(0)
  const { rows, meta, loading } = useList<DownloadItem>(
    'client-downloads',
    '/client/downloads',
    state,
    20,
  )

  async function fetchItem(item: DownloadItem) {
    setBusy(item.id)
    try {
      if (item.type === 'link') {
        // A link entry answers with the target address instead of a file.
        const { data } = await api.get<{ url: string }>(`/client/downloads/${item.id}`)
        window.open(data.url, '_blank', 'noopener,noreferrer')
      } else {
        await download(`/client/downloads/${item.id}`)
      }
    } catch (error) {
      toast.error(t('İndirilemedi'), error instanceof ApiError ? error.message : '')
    } finally {
      setBusy(0)
    }
  }

  return (
    <>
      <PageHeader title={t('İndirmeler')} description={t('Yazılım, kılavuz ve yapılandırma dosyaları.')} />

      <Card className="mb-4 p-4">
        <label htmlFor="dl-search" className="mb-1.5 block text-sm font-medium">
          {t('Dosyalarda ara')}</label>
        <div className="relative">
          <Search className="muted-text pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2" />
          <Input
            id="dl-search"
            className="pl-9"
            value={state.search}
            onChange={(event) => state.setSearch(event.target.value)}
            placeholder={t('Dosya adı veya açıklama…')}
          />
        </div>
      </Card>

      {loading ? (
        <LoadingBlock />
      ) : rows.length === 0 ? (
        <Card className="p-6">
          <EmptyState
            icon={<FileDown className="size-6" />}
            title={t('İndirilebilir dosya yok')}
            description={t('Hesabınıza tanımlı bir dosya bulunmuyor.')}
          />
        </Card>
      ) : (
        <div className="space-y-3">
          {rows.map((item) => (
            <Card key={item.id} className="flex flex-wrap items-center gap-4 p-4">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h3 className="font-semibold">{item.title}</h3>
                  {item.clients_only && <Badge tone="info">{t('Müşterilere özel')}</Badge>}
                </div>
                {item.description && (
                  <p className="muted-text mt-1 text-sm">{item.description}</p>
                )}
                <p className="muted-text mt-1 text-xs">
                  {item.type === 'link' ? t('Harici bağlantı') : fileSize(item.size)} ·{' '}
                  {item.download_count} {t('indirme')}</p>
              </div>
              <Button
                variant="secondary"
                size="sm"
                loading={busy === item.id}
                onClick={() => fetchItem(item)}
              >
                {item.type === 'link' ? (
                  <>
                    <ExternalLink className="size-4" /> {t('Aç')}</>
                ) : (
                  <>
                    <DownloadIcon className="size-4" /> {t('İndir')}</>
                )}
              </Button>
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

/** fileSize renders a byte count in the largest sensible unit. */
function fileSize(bytes: number): string {
  if (!bytes) return 'Boyut bilinmiyor'
  const units = ['B', 'KB', 'MB', 'GB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit += 1
  }
  return `${value.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`
}
