import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { t } from '@/i18n'
import { Badge, Button, CardBody, Checkbox, Field, Input, LoadingBlock, Modal, Select, Textarea, useToast } from '@/components/ui'

interface BundleItem { product_id: number; billing_cycle: string; discount_type: string; discount: string; setup_discount: string }
interface Bundle { id: number; name: string; description: string; hidden: boolean; apply_type: string; min_term: number; limited_uses: number; uses: number; items: BundleItem[] | null }
interface Product { id: number; name: string }

const CYCLES: [string, string][] = [['monthly', 'Aylık'], ['quarterly', '3 Aylık'], ['semiannually', '6 Aylık'], ['annually', 'Yıllık'], ['biennially', '2 Yıllık'], ['triennially', '3 Yıllık']]

/** BundlesPanel manages product bundles: several products sold together at
 *  a discount, the way the WHMCS Product Bundles screen does. */
export function BundlesPanel() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { data, isLoading } = useQuery({ queryKey: ['admin', 'bundles'], queryFn: () => fetchData<Bundle[]>('/admin/bundles', { per_page: 100 }) })
  const { data: products } = useQuery({ queryKey: ['admin', 'products', 'picker'], queryFn: () => fetchData<Product[]>('/admin/products', { per_page: 200 }) })
  const [editing, setEditing] = useState<Partial<Bundle> | null>(null)

  const refresh = () => void queryClient.invalidateQueries({ queryKey: ['admin', 'bundles'] })
  const save = useMutation({
    mutationFn: (bundle: Partial<Bundle>) => api.post('/admin/bundles', bundle),
    onSuccess: () => { toast.success(t('Paket kaydedildi')); setEditing(null); refresh() },
    onError: (error) => toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })
  const remove = useMutation({ mutationFn: (id: number) => api.delete(`/admin/bundles/${id}`), onSuccess: refresh })

  const productName = (id: number) => products?.find((p) => p.id === id)?.name ?? `#${id}`
  const items = editing?.items ?? []
  const setItem = (index: number, patch: Partial<BundleItem>) => setEditing({ ...editing, items: items.map((item, i) => (i === index ? { ...item, ...patch } : item)) })

  return (
    <CardBody className="space-y-4">
      <div className="flex items-start justify-between gap-3">
        <p className="muted-text text-sm">{t('Birlikte satılan ürünlere indirim tanımlayın; müşteri paneli paketleri ayrı bir sayfada listeler.')}</p>
        <Button size="sm" onClick={() => setEditing({ apply_type: 'percentage', items: [] })}><Plus className="size-4" /> {t('Paket ekle')}</Button>
      </div>
      {isLoading ? <LoadingBlock rows={3} /> : (data ?? []).length === 0 ? <p className="muted-text text-sm">{t('Henüz paket yok.')}</p> : (
        <div className="grid gap-3 md:grid-cols-2">
          {(data ?? []).map((bundle) => (
            <div key={bundle.id} className="rounded-xl border border-[var(--border)] p-4">
              <div className="flex items-start justify-between gap-2">
                <div><h3 className="font-medium">{bundle.name}</h3><p className="muted-text line-clamp-2 text-sm">{bundle.description}</p></div>
                <Badge tone={bundle.hidden ? 'neutral' : 'success'}>{bundle.hidden ? t('Gizli') : t('Satışta')}</Badge>
              </div>
              <ul className="muted-text mt-3 space-y-0.5 text-xs">
                {(bundle.items ?? []).map((item, i) => <li key={i}>{productName(item.product_id)} · {t(CYCLES.find((c) => c[0] === item.billing_cycle)?.[1] ?? item.billing_cycle)} · {item.discount_type === 'percentage' ? `%${item.discount}` : item.discount} {t('indirim')}</li>)}
              </ul>
              <div className="mt-3 flex gap-2">
                <Button variant="outline" size="sm" onClick={() => setEditing({ ...bundle, items: bundle.items ?? [] })}>{t('Düzenle')}</Button>
                <Button variant="ghost" size="sm" aria-label={t('Sil')} onClick={() => remove.mutate(bundle.id)}><Trash2 className="size-4" /></Button>
              </div>
            </div>
          ))}
        </div>
      )}
      {editing && (
        <Modal open onClose={() => setEditing(null)} size="lg" title={editing.id ? t('Paketi düzenle') : t('Yeni paket')}
          footer={<><Button variant="outline" onClick={() => setEditing(null)}>{t('Vazgeç')}</Button><Button loading={save.isPending} disabled={!editing.name} onClick={() => save.mutate(editing)}>{t('Kaydet')}</Button></>}>
          <div className="space-y-3">
            <Field label={t('Ad')} required><Input value={editing.name ?? ''} onChange={(event) => setEditing({ ...editing, name: event.target.value })} /></Field>
            <Field label={t('Açıklama')}><Textarea rows={2} value={editing.description ?? ''} onChange={(event) => setEditing({ ...editing, description: event.target.value })} /></Field>
            <div className="grid gap-3 sm:grid-cols-3">
              <Field label={t('En az dönem')}><Input type="number" min={0} value={editing.min_term ?? 0} onChange={(event) => setEditing({ ...editing, min_term: Number(event.target.value) })} /></Field>
              <Field label={t('Kullanım sınırı')} hint={t('0 = sınırsız')}><Input type="number" min={0} value={editing.limited_uses ?? 0} onChange={(event) => setEditing({ ...editing, limited_uses: Number(event.target.value) })} /></Field>
              <div className="pt-6"><Checkbox label={t('Mağazada gizle')} checked={editing.hidden ?? false} onChange={(event) => setEditing({ ...editing, hidden: event.target.checked })} /></div>
            </div>
            <div className="space-y-2">
              <h4 className="data-label">{t('Paket kalemleri')}</h4>
              {items.map((item, index) => (
                <div key={index} className="grid gap-2 rounded-lg border border-[var(--border)] p-2 sm:grid-cols-[2fr_1fr_1fr_1fr_auto]">
                  <Select value={item.product_id} onChange={(event) => setItem(index, { product_id: Number(event.target.value) })}><option value={0}>{t('Ürün')}</option>{(products ?? []).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</Select>
                  <Select value={item.billing_cycle} onChange={(event) => setItem(index, { billing_cycle: event.target.value })}>{CYCLES.map(([key, label]) => <option key={key} value={key}>{t(label)}</option>)}</Select>
                  <Select value={item.discount_type} onChange={(event) => setItem(index, { discount_type: event.target.value })}><option value="percentage">%</option><option value="fixed">{t('Tutar')}</option></Select>
                  <Input type="number" step="0.01" placeholder={t('İndirim')} value={item.discount} onChange={(event) => setItem(index, { discount: event.target.value })} />
                  <Button variant="ghost" size="sm" aria-label={t('Kaldır')} onClick={() => setEditing({ ...editing, items: items.filter((_, i) => i !== index) })}><Trash2 className="size-4" /></Button>
                </div>
              ))}
              <Button variant="outline" size="sm" onClick={() => setEditing({ ...editing, items: [...items, { product_id: 0, billing_cycle: 'annually', discount_type: 'percentage', discount: '10', setup_discount: '0' }] })}><Plus className="size-4" /> {t('Kalem ekle')}</Button>
            </div>
          </div>
        </Modal>
      )}
    </CardBody>
  )
}
