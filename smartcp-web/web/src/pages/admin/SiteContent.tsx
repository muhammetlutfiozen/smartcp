import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ExternalLink, Eye, EyeOff, GripVertical, Plus, Save, Trash2 } from 'lucide-react'
import {
  Badge,
  Button,
  CardBody,
  Checkbox,
  Field,
  Input,
  LoadingBlock,
  Modal,
  Select,
  Textarea,
  useToast,
} from '@/components/ui'
import { ApiError, api, fetchData } from '@/lib/api'
import { t } from '@/i18n'

interface LandingBlock {
  id: number
  kind: string
  title: string
  body: string
  icon: string
  meta: string
  link: string
  sort_order: number
  visible: boolean
}

type SettingGroups = Record<string, Record<string, string>>

const KINDS: { id: string; label: string; hint: string; hasIcon: boolean; hasMeta: boolean }[] = [
  {
    id: 'feature',
    label: t('Özellik kartları'),
    hint: t('Ana sayfadaki “Neden bizi seçmelisiniz?” bölümü.'),
    hasIcon: true,
    hasMeta: false,
  },
  {
    id: 'stat',
    label: t('Rakamlar'),
    hint: t('Hero altındaki dört rakam. Başlık rakamın kendisi, metin açıklaması.'),
    hasIcon: false,
    hasMeta: false,
  },
  {
    id: 'faq',
    label: t('Sıkça sorulan sorular'),
    hint: t('Başlık soru, metin cevaptır.'),
    hasIcon: false,
    hasMeta: false,
  },
  {
    id: 'testimonial',
    label: t('Müşteri yorumları'),
    hint: t('Başlık alanına yorumu, “Kaynak” alanına kişi ve firmayı yazın.'),
    hasIcon: false,
    hasMeta: true,
  },
]

/** COPY_FIELDS are the landing settings, grouped the way the page reads top to
 *  bottom so an operator edits in the order a visitor sees. */
const COPY_FIELDS: { section: string; fields: { key: string; label: string; long?: boolean; hint?: string }[] }[] = [
  {
    section: t('Üst bölüm (hero)'),
    fields: [
      { key: 'hero_tagline', label: t('Küçük etiket'), hint: t('Başlığın üstündeki rozet. Boş bırakılırsa gizlenir.') },
      { key: 'hero_title', label: t('Ana başlık'), long: true },
      { key: 'hero_text', label: t('Açıklama'), long: true },
      { key: 'hero_cta_label', label: t('Birincil düğme yazısı') },
      { key: 'hero_cta_link', label: t('Birincil düğme bağlantısı'), hint: t('Örn. #paketler veya /kayit') },
      { key: 'hero_secondary_label', label: t('İkincil düğme yazısı') },
      { key: 'hero_secondary_link', label: t('İkincil düğme bağlantısı') },
    ],
  },
  {
    section: t('Özellikler'),
    fields: [
      { key: 'features_title', label: t('Bölüm başlığı') },
      { key: 'features_text', label: t('Bölüm açıklaması'), long: true },
    ],
  },
  {
    section: 'Paketler',
    fields: [
      { key: 'plans_title', label: t('Bölüm başlığı') },
      { key: 'plans_text', label: t('Bölüm açıklaması'), long: true },
    ],
  },
  {
    section: t('Alan adı arama'),
    fields: [
      { key: 'domain_title', label: t('Bölüm başlığı') },
      { key: 'domain_text', label: t('Bölüm açıklaması'), long: true },
    ],
  },
  {
    section: t('S.S.S. ve kapanış'),
    fields: [
      { key: 'faq_title', label: t('S.S.S. başlığı') },
      { key: 'cta_title', label: t('Kapanış başlığı') },
      { key: 'cta_text', label: t('Kapanış açıklaması'), long: true },
      { key: 'cta_label', label: t('Kapanış düğme yazısı') },
    ],
  },
  {
    section: t('Alt bilgi ve iletişim'),
    fields: [
      { key: 'footer_text', label: t('Alt bilgi metni'), long: true },
      { key: 'contact_phone', label: t('Telefon') },
      { key: 'contact_address', label: t('Adres'), long: true },
    ],
  },
  {
    section: 'Arama motoru (SEO)',
    fields: [
      { key: 'meta_title', label: t('Sayfa başlığı'), hint: t('Boşsa firma adı ve ana başlık kullanılır.') },
      { key: 'meta_description', label: t('Açıklama etiketi'), long: true },
    ],
  },
]

export function SiteContentPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [copy, setCopy] = useState<Record<string, string>>({})
  const [kind, setKind] = useState('feature')
  const [editing, setEditing] = useState<Partial<LandingBlock> | null>(null)

  const settings = useQuery({
    queryKey: ['admin', 'settings'],
    queryFn: () => fetchData<SettingGroups>('/admin/settings'),
  })

  const blocks = useQuery({
    queryKey: ['admin', 'landing-blocks'],
    queryFn: () => fetchData<LandingBlock[]>('/admin/landing-blocks'),
  })

  useEffect(() => {
    if (settings.data?.landing) setCopy({ ...settings.data.landing })
  }, [settings.data])

  const saveCopy = useMutation({
    mutationFn: () =>
      api.put(
        '/admin/settings',
        // The settings endpoint takes fully qualified keys.
        Object.fromEntries(Object.entries(copy).map(([key, value]) => [`landing.${key}`, value])),
      ),
    onSuccess: () => {
      toast.success(t('Sayfa metinleri kaydedildi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'settings'] })
      void queryClient.invalidateQueries({ queryKey: ['landing'] })
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const saveBlock = useMutation({
    mutationFn: (block: Partial<LandingBlock>) => api.post('/admin/landing-blocks', block),
    onSuccess: () => {
      toast.success(t('Kart kaydedildi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'landing-blocks'] })
      void queryClient.invalidateQueries({ queryKey: ['landing'] })
      setEditing(null)
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const removeBlock = useMutation({
    mutationFn: (id: number) => api.delete(`/admin/landing-blocks/${id}`),
    onSuccess: () => {
      toast.success(t('Kart silindi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'landing-blocks'] })
      void queryClient.invalidateQueries({ queryKey: ['landing'] })
    },
    onError: (error) =>
      toast.error(t('Silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  if (settings.isLoading || blocks.isLoading) return <LoadingBlock rows={6} />

  const active = KINDS.find((item) => item.id === kind)!
  const rows = (blocks.data ?? []).filter((block) => block.kind === kind)
  const landingOn = copy.enabled !== 'false'

  /** move swaps a card with its neighbour and persists both orders. */
  function move(block: LandingBlock, direction: -1 | 1) {
    const index = rows.findIndex((row) => row.id === block.id)
    const neighbour = rows[index + direction]
    if (!neighbour) return
    saveBlock.mutate({ ...block, sort_order: neighbour.sort_order })
    saveBlock.mutate({ ...neighbour, sort_order: block.sort_order })
  }

  return (
    <>
      <CardBody className="space-y-8">
        <section className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-[var(--border)] p-4">
          <div>
            <h3 className="text-sm font-semibold">{t('Tanıtım sayfası')}</h3>
            <p className="muted-text text-sm">
              {t('Site kökünde (')}{window.location.origin}{t(') yayımlanan halka açık sayfa.')}</p>
          </div>
          <div className="flex items-center gap-3">
            <Checkbox
              label={t('Yayında')}
              checked={landingOn}
              onChange={(event) =>
                setCopy({ ...copy, enabled: event.target.checked ? 'true' : 'false' })
              }
            />
            <a
              href="/"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border)] px-3 py-2 text-sm hover:bg-[var(--muted)]"
            >
              <ExternalLink className="size-4" />
              {t('Önizle')}</a>
          </div>
        </section>

        {/* ------------------------------------------------------------ */}
        {/* Copy                                                          */}
        {/* ------------------------------------------------------------ */}
        {COPY_FIELDS.map((group) => (
          <section key={group.section}>
            <h3 className="data-label mb-3">{group.section}</h3>
            <div className="grid gap-4 sm:grid-cols-2">
              {group.fields.map((field) => (
                <Field
                  key={field.key}
                  label={field.label}
                  htmlFor={`lc-${field.key}`}
                  hint={field.hint}
                  className={field.long ? 'sm:col-span-2' : undefined}
                >
                  {field.long ? (
                    <Textarea
                      id={`lc-${field.key}`}
                      rows={2}
                      value={copy[field.key] ?? ''}
                      onChange={(event) =>
                        setCopy({ ...copy, [field.key]: event.target.value })
                      }
                    />
                  ) : (
                    <Input
                      id={`lc-${field.key}`}
                      value={copy[field.key] ?? ''}
                      onChange={(event) =>
                        setCopy({ ...copy, [field.key]: event.target.value })
                      }
                    />
                  )}
                </Field>
              ))}
            </div>
          </section>
        ))}

        <div className="flex flex-wrap items-center gap-3 border-t border-[var(--border)] pt-4">
          <Button onClick={() => saveCopy.mutate()} loading={saveCopy.isPending}>
            <Save className="size-4" /> {t('Metinleri kaydet')}</Button>
          <Checkbox
            label={t('Paket bölümünü göster')}
            checked={copy.plans_visible !== 'false'}
            onChange={(event) =>
              setCopy({ ...copy, plans_visible: event.target.checked ? 'true' : 'false' })
            }
          />
          <Checkbox
            label={t('Alan adı aramayı göster')}
            checked={copy.domain_search_visible !== 'false'}
            onChange={(event) =>
              setCopy({
                ...copy,
                domain_search_visible: event.target.checked ? 'true' : 'false',
              })
            }
          />
        </div>

        {/* ------------------------------------------------------------ */}
        {/* Blocks                                                        */}
        {/* ------------------------------------------------------------ */}
        <section className="border-t border-[var(--border)] pt-6">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h3 className="text-sm font-semibold">{t('Sayfa kartları')}</h3>
              <p className="muted-text text-sm">{active.hint}</p>
            </div>
            <Button
              size="sm"
              onClick={() =>
                setEditing({
                  kind,
                  title: '',
                  body: '',
                  icon: '',
                  meta: '',
                  visible: true,
                  sort_order: (rows.at(-1)?.sort_order ?? 0) + 1,
                })
              }
            >
              <Plus className="size-4" /> {t('Kart ekle')}</Button>
          </div>

          <div className="mb-4 flex flex-wrap gap-2">
            {KINDS.map((item) => (
              <button
                key={item.id}
                type="button"
                onClick={() => setKind(item.id)}
                className={
                  kind === item.id
                    ? 'rounded-full border border-transparent bg-[var(--primary)] px-3 py-1.5 text-sm text-white'
                    : 'rounded-full border border-[var(--border)] px-3 py-1.5 text-sm hover:bg-[var(--muted)]'
                }
              >
                {item.label}
              </button>
            ))}
          </div>

          {rows.length === 0 ? (
            <p className="muted-text text-sm">{t('Bu bölümde kart yok.')}</p>
          ) : (
            <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
              {rows.map((block, index) => (
                <li key={block.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                  <div className="flex flex-col">
                    <button
                      type="button"
                      aria-label={t('Yukarı taşı')}
                      disabled={index === 0}
                      onClick={() => move(block, -1)}
                      className="muted-text text-xs disabled:opacity-30"
                    >
                      ▲
                    </button>
                    <button
                      type="button"
                      aria-label={t('Aşağı taşı')}
                      disabled={index === rows.length - 1}
                      onClick={() => move(block, 1)}
                      className="muted-text text-xs disabled:opacity-30"
                    >
                      ▼
                    </button>
                  </div>
                  <GripVertical className="muted-text size-4 shrink-0" aria-hidden />
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">{block.title || '—'}</p>
                    <p className="muted-text line-clamp-1 text-sm">{block.body || block.meta}</p>
                  </div>
                  {!block.visible && <Badge tone="neutral">{t('Gizli')}</Badge>}
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={block.visible ? t('Gizle') : t('Göster')}
                    onClick={() => saveBlock.mutate({ ...block, visible: !block.visible })}
                  >
                    {block.visible ? <Eye className="size-4" /> : <EyeOff className="size-4" />}
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => setEditing({ ...block })}>
                    {t('Düzenle')}</Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t('{0} kartını sil', { 0: block.title })}
                    onClick={() => removeBlock.mutate(block.id)}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </section>
      </CardBody>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Kartı düzenle') : t('Yeni kart')}
        size="lg"
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={saveBlock.isPending}
              onClick={() => editing && saveBlock.mutate(editing)}
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Bölüm')} htmlFor="lb-kind">
              <Select
                id="lb-kind"
                value={editing.kind ?? 'feature'}
                onChange={(event) => setEditing({ ...editing, kind: event.target.value })}
              >
                {KINDS.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.label}
                  </option>
                ))}
              </Select>
            </Field>

            <Field
              label={editing.kind === 'stat' ? t('Rakam') : t('Başlık')}
              htmlFor="lb-title"
              required
            >
              <Input
                id="lb-title"
                value={editing.title ?? ''}
                onChange={(event) => setEditing({ ...editing, title: event.target.value })}
              />
            </Field>

            {editing.kind !== 'testimonial' && (
              <Field
                label={editing.kind === 'stat' ? t('Açıklama') : t('Metin')}
                htmlFor="lb-body"
              >
                <Textarea
                  id="lb-body"
                  rows={3}
                  value={editing.body ?? ''}
                  onChange={(event) => setEditing({ ...editing, body: event.target.value })}
                />
              </Field>
            )}

            {editing.kind === 'testimonial' && (
              <Field label={t('Kaynak')} htmlFor="lb-meta" hint={t('Örn. Elif Kaya · Kurucu, Atölye')}>
                <Input
                  id="lb-meta"
                  value={editing.meta ?? ''}
                  onChange={(event) => setEditing({ ...editing, meta: event.target.value })}
                />
              </Field>
            )}

            {editing.kind === 'feature' && (
              <Field
                label={t('Simge')}
                htmlFor="lb-icon"
                hint={t('Lucide simge adı: Zap, ShieldCheck, Globe, Gauge, Headset…')}
              >
                <Input
                  id="lb-icon"
                  className="font-mono"
                  value={editing.icon ?? ''}
                  onChange={(event) => setEditing({ ...editing, icon: event.target.value })}
                />
              </Field>
            )}

            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('Sıra')} htmlFor="lb-sort">
                <Input
                  id="lb-sort"
                  type="number"
                  value={editing.sort_order ?? 0}
                  onChange={(event) =>
                    setEditing({ ...editing, sort_order: Number(event.target.value) })
                  }
                />
              </Field>
              <div className="flex items-end">
                <Checkbox
                  label={t('Sayfada göster')}
                  checked={editing.visible ?? true}
                  onChange={(event) =>
                    setEditing({ ...editing, visible: event.target.checked })
                  }
                />
              </div>
            </div>
          </div>
        )}
      </Modal>
    </>
  )
}
