import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { BookOpen, Search, ThumbsDown, ThumbsUp } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  LoadingBlock,
  Modal,
  useToast,
} from '@/components/ui'
import { useList, useListState } from '@/hooks/useList'
import { api, fetchData } from '@/lib/api'
import { t } from '@/i18n'

interface Article {
  id: number
  title: string
  slug: string
  text: string
  views: number
  useful: number
  not_useful: number
  tags: string[] | null
}

interface Category {
  id: number
  name: string
  slug: string
  description: string
}

export default function ClientKnowledgebase() {
  const state = useListState('-views')
  const toast = useToast()
  const [open, setOpen] = useState<Article | null>(null)
  const [rated, setRated] = useState(false)

  const { rows, loading } = useList<Article>(
    'kb-articles-public',
    '/support/knowledgebase',
    state,
    24,
  )
  const categories = useQuery({
    queryKey: ['kb-categories-public'],
    queryFn: () => fetchData<Category[]>('/support/knowledgebase/categories'),
  })

  const activeCategory = state.filters.category_id ?? ''

  function show(article: Article) {
    setOpen(article)
    setRated(false)
  }

  async function rate(useful: boolean) {
    if (!open) return
    try {
      await api.post(`/support/knowledgebase/${open.id}/rate`, { useful })
      setRated(true)
      toast.success(t('Teşekkürler'), t('Geri bildiriminiz kaydedildi.'))
    } catch {
      toast.error(t('Geri bildirim gönderilemedi'))
    }
  }

  return (
    <>
      <PageHeader
        title={t('Bilgi Bankası')}
        description={t('Sık sorulan sorular ve kurulum rehberleri.')}
      />

      <Card className="mb-4 p-4">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <div className="flex-1">
            <label htmlFor="kb-search" className="mb-1.5 block text-sm font-medium">
              {t('Makalelerde ara')}</label>
            <div className="relative">
              <Search className="muted-text pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2" />
              <Input
                id="kb-search"
                className="pl-9"
                value={state.search}
                onChange={(event) => state.setSearch(event.target.value)}
                placeholder={t('Örneğin: e-posta hesabı oluşturma…')}
              />
            </div>
          </div>
        </div>

        {(categories.data?.length ?? 0) > 0 && (
          <div className="mt-3 flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => state.setFilter('category_id', '')}
              className={chipClass(activeCategory === '')}
            >
              {t('Tümü')}</button>
            {categories.data?.map((category) => (
              <button
                key={category.id}
                type="button"
                onClick={() => state.setFilter('category_id', String(category.id))}
                className={chipClass(activeCategory === String(category.id))}
              >
                {category.name}
              </button>
            ))}
          </div>
        )}
      </Card>

      {loading ? (
        <LoadingBlock />
      ) : rows.length === 0 ? (
        <Card className="p-6">
          <EmptyState
            icon={<BookOpen className="size-6" />}
            title={t('Makale bulunamadı')}
            description={t('Aradığınızı bulamadıysanız destek talebi açabilirsiniz.')}
          />
        </Card>
      ) : (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {rows.map((article) => (
            <Card key={article.id} className="flex flex-col p-4">
              <h3 className="font-semibold leading-snug">{article.title}</h3>
              <p className="muted-text mt-2 line-clamp-3 flex-1 text-sm">
                {stripHTML(article.text).slice(0, 180)}
              </p>
              <div className="mt-3 flex items-center justify-between">
                <span className="muted-text text-xs">{article.views} {t('görüntülenme')}</span>
                <Button variant="ghost" size="sm" onClick={() => show(article)}>
                  {t('Oku')}</Button>
              </div>
            </Card>
          ))}
        </div>
      )}

      <Modal open={!!open} onClose={() => setOpen(null)} title={open?.title ?? ''} size="lg">
        {open && (
          <div className="space-y-4">
            {open.tags && open.tags.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {(open.tags ?? []).map((tag) => (
                  <Badge key={tag} tone="neutral">
                    {tag}
                  </Badge>
                ))}
              </div>
            )}
            {/* Articles are staff-authored HTML, rendered in a sandboxed frame
                so a pasted script can never run in the panel's origin. */}
            <iframe
              title={open.title}
              srcDoc={articleFrame(open.text)}
              sandbox=""
              className="h-[55vh] w-full rounded-lg border border-[var(--border)] bg-white"
            />
            <div className="flex items-center gap-3 border-t border-[var(--border)] pt-3">
              <span className="text-sm font-medium">{t('Bu makale yardımcı oldu mu?')}</span>
              <Button
                variant="secondary"
                size="sm"
                disabled={rated}
                onClick={() => rate(true)}
              >
                <ThumbsUp className="size-4" /> {t('Evet')}</Button>
              <Button
                variant="secondary"
                size="sm"
                disabled={rated}
                onClick={() => rate(false)}
              >
                <ThumbsDown className="size-4" /> {t('Hayır')}</Button>
            </div>
          </div>
        )}
      </Modal>
    </>
  )
}

function chipClass(active: boolean): string {
  return [
    'rounded-full border px-3 py-1 text-sm transition-colors',
    'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]',
    active
      ? 'border-transparent bg-[var(--accent)] text-white'
      : 'border-[var(--border)] hover:bg-[var(--surface-2)]',
  ].join(' ')
}

/** stripHTML renders a plain-text preview of an article body. */
function stripHTML(value: string): string {
  return value.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim()
}

/** articleFrame wraps the stored body in readable typography. */
function articleFrame(body: string): string {
  return `<!doctype html><meta charset="utf-8">
<style>
  body { font: 15px/1.65 Inter, system-ui, sans-serif; color:#0f172a; margin:20px; }
  h1,h2,h3 { line-height:1.3; margin:1.4em 0 .5em; }
  code,pre { font-family: 'JetBrains Mono', monospace; background:#f1f5f9; border-radius:6px; }
  pre { padding:12px; overflow-x:auto; }
  code { padding:1px 4px; }
  img { max-width:100%; height:auto; }
  table { border-collapse:collapse; }
  td,th { border:1px solid #e2e8f0; padding:6px 10px; }
</style>
${body}`
}
