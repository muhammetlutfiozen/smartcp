import { useState } from 'react'
import { Plus, BookOpen, Megaphone, AlertTriangle, Download } from 'lucide-react'
import { useCollection } from '@/hooks/useCollection'
import { SiteContentPanel } from './SiteContent'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { date } from '@/lib/format'
import {
  Badge, Button, Card, CardBody, Checkbox, Field, Input, LoadingBlock, Modal,
  Select, Tabs, Textarea,
} from '@/components/ui'
import { t } from '@/i18n'

export default function AdminContent() {
  const [tab, setTab] = useTabParam('site')

  return (
    <>
      <PageHeader
        title={t('İçerik')}
        description={t('Tanıtım sayfası, bilgi bankası, duyurular, ağ bildirimleri ve indirmeler.')}
      />
      <Card>
        <Tabs
          tabs={[
            { id: 'site', label: t('Tanıtım sayfası') },
            { id: 'knowledgebase', label: t('Bilgi bankası') },
            { id: 'categories', label: t('BB kategorileri') },
            { id: 'announcements', label: t('Duyurular') },
            { id: 'network', label: t('Ağ bildirimleri') },
            { id: 'downloads', label: t('İndirmeler') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'site' && <SiteContentPanel />}
        {tab === 'knowledgebase' && <KnowledgebasePanel />}
        {tab === 'categories' && <KBCategoryPanel />}
        {tab === 'announcements' && <AnnouncementPanel />}
        {tab === 'network' && <NetworkPanel />}
        {tab === 'downloads' && <DownloadPanel />}
      </Card>
    </>
  )
}

interface Article {
  id: number
  title: string
  slug: string
  text: string
  views: number
  published: boolean
}

function KnowledgebasePanel() {
  const { list, save } = useCollection<Article>('kb-articles', '/admin/kb-articles')
  const [editing, setEditing] = useState<Partial<Article> | null>(null)

  if (list.isLoading) return <LoadingBlock rows={5} />

  return (
    <>
      <div className="flex justify-end border-b border-[var(--border)] p-4">
        <Button onClick={() => setEditing({ published: true })}>
          <Plus className="size-4" />
          {t('Yeni makale')}</Button>
      </div>
      <ul className="divide-y divide-[var(--border)]">
        {list.data?.map((article) => (
          <li key={article.id} className="flex items-center gap-3 px-5 py-3">
            <BookOpen className="muted-text size-4" />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium">{article.title}</p>
              <p className="muted-text text-xs">{article.views} {t('görüntülenme')}</p>
            </div>
            {!article.published && <Badge tone="neutral">{t('Taslak')}</Badge>}
            <Button variant="ghost" size="sm" onClick={() => setEditing(article)}>
              {t('Düzenle')}</Button>
          </li>
        ))}
        {list.data?.length === 0 && (
          <li className="muted-text px-5 py-8 text-center text-sm">{t('Makale yok.')}</li>
        )}
      </ul>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Makaleyi düzenle') : t('Yeni makale')}
        size="xl"
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() =>
                save.mutate(editing!, {
                  onSuccess: () => setEditing(null),
                })
              }
            >
              {t('Kaydet')}</Button>
          </>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Başlık')} htmlFor="kb-title" required>
              <Input
                id="kb-title"
                value={editing.title ?? ''}
                onChange={(event) => setEditing({ ...editing, title: event.target.value })}
              />
            </Field>
            <Field label={t('İçerik')} htmlFor="kb-text" required>
              <Textarea
                id="kb-text"
                rows={14}
                value={editing.text ?? ''}
                onChange={(event) => setEditing({ ...editing, text: event.target.value })}
              />
            </Field>
            <Checkbox
              label={t('Yayında')}
              checked={editing.published ?? true}
              onChange={(event) => setEditing({ ...editing, published: event.target.checked })}
            />
          </div>
        )}
      </Modal>
    </>
  )
}

interface Announcement {
  id: number
  title: string
  body: string
  date: string
  published: boolean
}

function AnnouncementPanel() {
  const { list, save } = useCollection<Announcement>('announcements', '/admin/announcements')
  const [editing, setEditing] = useState<Partial<Announcement> | null>(null)

  if (list.isLoading) return <LoadingBlock rows={5} />

  return (
    <>
      <div className="flex justify-end border-b border-[var(--border)] p-4">
        <Button onClick={() => setEditing({ published: true })}>
          <Plus className="size-4" />
          {t('Yeni duyuru')}</Button>
      </div>
      <ul className="divide-y divide-[var(--border)]">
        {list.data?.map((announcement) => (
          <li key={announcement.id} className="flex items-center gap-3 px-5 py-3">
            <Megaphone className="muted-text size-4" />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium">{announcement.title}</p>
              <p className="muted-text text-xs">{date(announcement.date)}</p>
            </div>
            {!announcement.published && <Badge tone="neutral">{t('Taslak')}</Badge>}
            <Button variant="ghost" size="sm" onClick={() => setEditing(announcement)}>
              {t('Düzenle')}</Button>
          </li>
        ))}
        {list.data?.length === 0 && (
          <li className="muted-text px-5 py-8 text-center text-sm">{t('Duyuru yok.')}</li>
        )}
      </ul>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Duyuruyu düzenle') : t('Yeni duyuru')}
        size="lg"
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() => save.mutate(editing!, { onSuccess: () => setEditing(null) })}
            >
              {t('Kaydet')}</Button>
          </>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Başlık')} htmlFor="ann-title" required>
              <Input
                id="ann-title"
                value={editing.title ?? ''}
                onChange={(event) => setEditing({ ...editing, title: event.target.value })}
              />
            </Field>
            <Field label={t('İçerik')} htmlFor="ann-body" required>
              <Textarea
                id="ann-body"
                rows={10}
                value={editing.body ?? ''}
                onChange={(event) => setEditing({ ...editing, body: event.target.value })}
              />
            </Field>
            <Checkbox
              label={t('Yayında')}
              checked={editing.published ?? true}
              onChange={(event) => setEditing({ ...editing, published: event.target.checked })}
            />
          </div>
        )}
      </Modal>
    </>
  )
}

interface NetworkIssue {
  id: number
  title: string
  type: string
  priority: string
  status: string
  start_date: string
  description: string
  public: boolean
}

function NetworkPanel() {
  const { list, save } = useCollection<NetworkIssue>('network-issues', '/admin/network-issues')
  const [editing, setEditing] = useState<Partial<NetworkIssue> | null>(null)

  if (list.isLoading) return <LoadingBlock rows={5} />

  return (
    <>
      <div className="flex justify-end border-b border-[var(--border)] p-4">
        <Button onClick={() => setEditing({ type: 'outage', priority: 'medium', status: 'reported', public: true })}>
          <Plus className="size-4" />
          {t('Yeni bildirim')}</Button>
      </div>
      <ul className="divide-y divide-[var(--border)]">
        {list.data?.map((issue) => (
          <li key={issue.id} className="flex items-center gap-3 px-5 py-3">
            <AlertTriangle className="muted-text size-4" />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium">{issue.title}</p>
              <p className="muted-text text-xs">{date(issue.start_date)}</p>
            </div>
            <Badge tone={issue.status === 'resolved' ? 'success' : 'warning'}>{issue.status}</Badge>
            <Button variant="ghost" size="sm" onClick={() => setEditing(issue)}>
              {t('Düzenle')}</Button>
          </li>
        ))}
        {list.data?.length === 0 && (
          <li className="muted-text px-5 py-8 text-center text-sm">{t('Bildirim yok.')}</li>
        )}
      </ul>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Bildirimi düzenle') : t('Yeni ağ bildirimi')}
        size="lg"
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() => save.mutate(editing!, { onSuccess: () => setEditing(null) })}
            >
              {t('Kaydet')}</Button>
          </>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Başlık')} htmlFor="net-title" required>
              <Input
                id="net-title"
                value={editing.title ?? ''}
                onChange={(event) => setEditing({ ...editing, title: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-3">
              <Field label={t('Tip')} htmlFor="net-type">
                <Select
                  id="net-type"
                  value={editing.type ?? 'outage'}
                  onChange={(event) => setEditing({ ...editing, type: event.target.value })}
                >
                  <option value="outage">{t('Kesinti')}</option>
                  <option value="scheduled">{t('Planlı bakım')}</option>
                  <option value="degraded">{t('Performans sorunu')}</option>
                </Select>
              </Field>
              <Field label={t('Öncelik')} htmlFor="net-priority">
                <Select
                  id="net-priority"
                  value={editing.priority ?? 'medium'}
                  onChange={(event) => setEditing({ ...editing, priority: event.target.value })}
                >
                  <option value="low">{t('Düşük')}</option>
                  <option value="medium">{t('Orta')}</option>
                  <option value="high">{t('Yüksek')}</option>
                </Select>
              </Field>
              <Field label={t('Durum')} htmlFor="net-status">
                <Select
                  id="net-status"
                  value={editing.status ?? 'reported'}
                  onChange={(event) => setEditing({ ...editing, status: event.target.value })}
                >
                  <option value="reported">{t('Bildirildi')}</option>
                  <option value="investigating">{t('İnceleniyor')}</option>
                  <option value="in_progress">{t('Çalışılıyor')}</option>
                  <option value="resolved">{t('Çözüldü')}</option>
                </Select>
              </Field>
            </div>
            <Field label={t('Açıklama')} htmlFor="net-desc">
              <Textarea
                id="net-desc"
                rows={6}
                value={editing.description ?? ''}
                onChange={(event) => setEditing({ ...editing, description: event.target.value })}
              />
            </Field>
            <Checkbox
              label={t('Müşterilere göster')}
              checked={editing.public ?? true}
              onChange={(event) => setEditing({ ...editing, public: event.target.checked })}
            />
          </div>
        )}
      </Modal>
    </>
  )
}

interface DownloadItem {
  id: number
  title: string
  description: string
  type: string
  location: string
  clients_only: boolean
  hidden: boolean
  download_count: number
}

function DownloadPanel() {
  const { list, save } = useCollection<DownloadItem>('downloads', '/admin/downloads')
  const [editing, setEditing] = useState<Partial<DownloadItem> | null>(null)

  if (list.isLoading) return <LoadingBlock rows={5} />

  return (
    <>
      <div className="flex justify-end border-b border-[var(--border)] p-4">
        <Button onClick={() => setEditing({ type: 'link', clients_only: true })}>
          <Plus className="size-4" />
          {t('Yeni indirme')}</Button>
      </div>
      <ul className="divide-y divide-[var(--border)]">
        {list.data?.map((item) => (
          <li key={item.id} className="flex items-center gap-3 px-5 py-3">
            <Download className="muted-text size-4" />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium">{item.title}</p>
              <p className="muted-text truncate text-xs">{item.location}</p>
            </div>
            <span className="muted-text tabular text-xs">{item.download_count} {t('indirme')}</span>
            <Button variant="ghost" size="sm" onClick={() => setEditing(item)}>
              {t('Düzenle')}</Button>
          </li>
        ))}
        {list.data?.length === 0 && (
          <li className="muted-text px-5 py-8 text-center text-sm">{t('İndirme yok.')}</li>
        )}
      </ul>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('İndirmeyi düzenle') : t('Yeni indirme')}
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() => save.mutate(editing!, { onSuccess: () => setEditing(null) })}
            >
              {t('Kaydet')}</Button>
          </>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Başlık')} htmlFor="dl-title" required>
              <Input
                id="dl-title"
                value={editing.title ?? ''}
                onChange={(event) => setEditing({ ...editing, title: event.target.value })}
              />
            </Field>
            <Field label={t('Bağlantı / dosya yolu')} htmlFor="dl-location" required>
              <Input
                id="dl-location"
                value={editing.location ?? ''}
                onChange={(event) => setEditing({ ...editing, location: event.target.value })}
              />
            </Field>
            <Field label={t('Açıklama')} htmlFor="dl-desc">
              <Textarea
                id="dl-desc"
                rows={4}
                value={editing.description ?? ''}
                onChange={(event) => setEditing({ ...editing, description: event.target.value })}
              />
            </Field>
            <Checkbox
              label={t('Sadece müşteriler')}
              checked={editing.clients_only ?? true}
              onChange={(event) => setEditing({ ...editing, clients_only: event.target.checked })}
            />
          </div>
        )}
      </Modal>
    </>
  )
}

interface KBCategory {
  id: number
  parent_id: number
  name: string
  slug: string
  description: string
  hidden: boolean
  sort_order: number
}

/** KBCategoryPanel groups knowledgebase articles for the client filter chips. */
function KBCategoryPanel() {
  const { list, save, remove } = useCollection<KBCategory>('kb-categories', '/admin/kb-categories')
  const [editing, setEditing] = useState<Partial<KBCategory> | null>(null)

  if (list.isLoading) return <LoadingBlock />

  const rows = list.data ?? []

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">{t('Bilgi bankası kategorileri')}</h3>
            <p className="muted-text text-sm">
              {t('Makaleler müşteri panelinde bu kategorilere göre filtrelenir.')}</p>
          </div>
          <Button
            size="sm"
            onClick={() => setEditing({ name: '', slug: '', description: '', sort_order: 0 })}
          >
            <Plus className="size-4" /> {t('Kategori ekle')}</Button>
        </div>

        {rows.length === 0 ? (
          <p className="muted-text text-sm">{t('Kategori yok.')}</p>
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {rows.map((category) => (
              <li key={category.id} className="flex flex-wrap items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{category.name}</p>
                  <p className="muted-text font-mono text-xs">{category.slug}</p>
                </div>
                {category.hidden && <Badge tone="neutral">{t('Gizli')}</Badge>}
                <Button variant="ghost" size="sm" onClick={() => setEditing({ ...category })}>
                  {t('Düzenle')}</Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(category.id)}
                  aria-label={category.name + ' kategorisini sil'}
                >
                  {t('Sil')}</Button>
              </li>
            ))}
          </ul>
        )}
      </CardBody>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Kategoriyi düzenle') : t('Yeni kategori')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() =>
                editing && save.mutate(editing, { onSuccess: () => setEditing(null) })
              }
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Kategori adı')} htmlFor="kbc-name" required>
              <Input
                id="kbc-name"
                value={editing.name ?? ''}
                onChange={(event) => setEditing({ ...editing, name: event.target.value })}
              />
            </Field>
            <Field label={t('Kısa ad (slug)')} htmlFor="kbc-slug" hint={t('Boşsa addan üretilir.')}>
              <Input
                id="kbc-slug"
                className="font-mono"
                value={editing.slug ?? ''}
                onChange={(event) => setEditing({ ...editing, slug: event.target.value })}
              />
            </Field>
            <Field label={t('Açıklama')} htmlFor="kbc-desc">
              <Textarea
                id="kbc-desc"
                rows={2}
                value={editing.description ?? ''}
                onChange={(event) => setEditing({ ...editing, description: event.target.value })}
              />
            </Field>
            <Checkbox
              label={t('Müşteri panelinde gizle')}
              checked={editing.hidden ?? false}
              onChange={(event) => setEditing({ ...editing, hidden: event.target.checked })}
            />
          </div>
        )}
      </Modal>
    </>
  )
}
