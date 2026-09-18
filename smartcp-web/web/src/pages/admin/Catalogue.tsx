import { useEffect, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { DownloadCloud, Layers, Plus, Trash2 } from 'lucide-react'
import { DataTable, type Column } from '@/components/DataTable'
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
import { useCollection } from '@/hooks/useCollection'
import { ApiError, api, fetchData } from '@/lib/api'
import { money } from '@/lib/format'
import { cycleLabel } from '@/lib/status'
import { t } from '@/i18n'

interface Currency {
  id: number
  code: string
  is_default: boolean
}

/** CYCLES are the recurring terms a price row carries, in catalogue order. */
const CYCLES: { key: keyof PriceRow; label: string }[] = [
  { key: 'monthly', label: t('Aylık') },
  { key: 'quarterly', label: t('3 Aylık') },
  { key: 'semiannually', label: t('6 Aylık') },
  { key: 'annually', label: t('Yıllık') },
  { key: 'biennially', label: t('2 Yıllık') },
  { key: 'triennially', label: t('3 Yıllık') },
]

export interface PriceRow {
  currency_id: number
  setup: string
  monthly: string
  quarterly: string
  semiannually: string
  annually: string
  biennially: string
  triennially: string
}

function blankPrice(currencyID: number): PriceRow {
  return {
    currency_id: currencyID,
    setup: '0',
    monthly: '-1',
    quarterly: '-1',
    semiannually: '-1',
    annually: '-1',
    biennially: '-1',
    triennially: '-1',
  }
}

/** useCurrencies loads the configured currencies once for every price editor. */
export function useCurrencies() {
  return useQuery({
    queryKey: ['admin', 'currencies'],
    queryFn: () => fetchData<Currency[]>('/admin/currencies', { per_page: 50 }),
  })
}

/** PriceMatrix edits the per-currency, per-cycle price grid a product, addon or
 *  configurable option carries. A value of -1 means "not offered on this term",
 *  which is how the pricing service reads an unavailable cycle. */
export function PriceMatrix({
  relType,
  recordID,
  onSaved,
}: {
  relType: 'product' | 'addon' | 'configoption'
  recordID: number
  onSaved?: () => void
}) {
  const toast = useToast()
  const currencies = useCurrencies()
  const [rows, setRows] = useState<PriceRow[]>([])

  const existing = useQuery({
    queryKey: ['admin', 'prices', relType, recordID],
    queryFn: () =>
      fetchData<PriceRow[]>('/admin/prices', { rel_type: relType, rel_id: recordID }),
    enabled: recordID > 0,
  })

  useEffect(() => {
    const list = currencies.data ?? []
    if (list.length === 0 || existing.isLoading) return
    setRows(
      list.map((currency) => {
        const found = (existing.data ?? []).find((row) => row.currency_id === currency.id)
        return found ? { ...found } : blankPrice(currency.id)
      }),
    )
  }, [currencies.data, existing.data, existing.isLoading])

  const save = useMutation({
    mutationFn: () =>
      // Every catalogue record's prices go through the product endpoint; the
      // rel_type in the body says which kind of record the id belongs to.
      api.post(`/admin/products/${recordID}/prices`, {
        rel_type: relType,
        prices: rows,
      }),
    onSuccess: () => {
      toast.success(t('Fiyatlar kaydedildi'))
      onSaved?.()
    },
    onError: (error) =>
      toast.error(t('Fiyatlar kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  if (currencies.isLoading || existing.isLoading) return <LoadingBlock />
  if ((currencies.data ?? []).length === 0) {
    return (
      <p className="muted-text text-sm">
        {t('Önce Ayarlar → Para birimleri bölümünden en az bir para birimi tanımlayın.')}</p>
    )
  }

  const set = (index: number, key: keyof PriceRow, value: string) =>
    setRows((current) =>
      current.map((row, i) => (i === index ? { ...row, [key]: value } : row)),
    )

  return (
    <div className="space-y-3">
      <p className="muted-text text-sm">
        {t('Boş bırakmak yerine')}{' '}<code>-1</code> {t('yazın: o dönem satışa kapalı olur.')}</p>
      <div className="overflow-x-auto">
        <table className="w-full min-w-max text-sm">
          <thead>
            <tr className="border-b border-[var(--border)] text-left">
              <th className="data-label py-2 pr-3">{t('Para birimi')}</th>
              <th className="data-label py-2 pr-3">{t('Kurulum')}</th>
              {CYCLES.map((cycle) => (
                <th key={cycle.key} className="data-label py-2 pr-3">
                  {cycle.label}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row, index) => {
              const currency = currencies.data?.find((item) => item.id === row.currency_id)
              return (
                <tr key={row.currency_id} className="border-b border-[var(--border)]">
                  <td className="py-2 pr-3 font-medium">{currency?.code ?? row.currency_id}</td>
                  <td className="py-2 pr-3">
                    <label htmlFor={`p-${row.currency_id}-setup`} className="sr-only">
                      {currency?.code} {t('kurulum ücreti')}</label>
                    <Input
                      id={`p-${row.currency_id}-setup`}
                      className="w-24"
                      value={row.setup}
                      onChange={(event) => set(index, 'setup', event.target.value)}
                    />
                  </td>
                  {CYCLES.map((cycle) => (
                    <td key={cycle.key} className="py-2 pr-3">
                      <label htmlFor={`p-${row.currency_id}-${cycle.key}`} className="sr-only">
                        {currency?.code} {cycle.label} {t('fiyatı')}</label>
                      <Input
                        id={`p-${row.currency_id}-${cycle.key}`}
                        className="w-24"
                        value={String(row[cycle.key])}
                        onChange={(event) => set(index, cycle.key, event.target.value)}
                      />
                    </td>
                  ))}
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      <Button size="sm" loading={save.isPending} onClick={() => save.mutate()}>
        {t('Fiyatları kaydet')}</Button>
    </div>
  )
}

/* ------------------------------------------------------------------ */
/* Configurable options                                                */
/* ------------------------------------------------------------------ */

/** useChildResource writes to an endpoint that has no list route: the parent
 *  query owns the data, so a save or delete just refreshes the parent. */
function useChildResource<T extends { id: number }>(path: string, refresh: () => void) {
  const toast = useToast()

  const save = useMutation({
    mutationFn: (record: Partial<T>) => api.post<T>(path, record),
    onSuccess: () => {
      toast.success(t('Kaydedildi'))
      refresh()
    },
    onError: (error: unknown) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const remove = useMutation({
    mutationFn: (id: number) => api.delete(`${path}/${id}`),
    onSuccess: () => {
      toast.success(t('Silindi'))
      refresh()
    },
    onError: (error: unknown) =>
      toast.error(t('Silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  return { save, remove }
}

interface OptionValue {
  id: number
  option_id: number
  name: string
  sort_order: number
  hidden: boolean
}

interface ConfigOption {
  id: number
  group_id: number
  name: string
  friendly_name: string
  type: string
  qty_min: number
  qty_max: number
  sort_order: number
  hidden: boolean
  required: boolean
  values: OptionValue[] | null
}

interface OptionGroup {
  id: number
  name: string
  description: string
  options: ConfigOption[] | null
}

const OPTION_TYPES: Record<string, string> = {
  dropdown: t('Açılır liste'),
  radio: t('Seçenek düğmesi'),
  yesno: t('Evet / Hayır'),
  quantity: 'Adet',
  text: t('Metin'),
  textarea: 'Uzun metin',
}

export function ConfigOptionsPanel() {
  // The group endpoint already returns options with their values nested, so the
  // panel reads the whole tree from one query and only writes to the child
  // endpoints (which are write-only on the API).
  const groups = useCollection<OptionGroup>('config-option-groups', '/admin/config-option-groups')
  const options = useChildResource<ConfigOption>('/admin/config-options', groups.invalidate)
  const values = useChildResource<OptionValue>('/admin/config-option-values', groups.invalidate)

  const [editingGroup, setEditingGroup] = useState<Partial<OptionGroup> | null>(null)
  const [editingOption, setEditingOption] = useState<Partial<ConfigOption> | null>(null)
  const [editingValue, setEditingValue] = useState<Partial<OptionValue> | null>(null)
  const [pricingValue, setPricingValue] = useState<OptionValue | null>(null)

  if (groups.loading) return <LoadingBlock />

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">{t('Yapılandırılabilir seçenekler')}</h3>
            <p className="muted-text text-sm">
              {t('Sipariş formunda müşterinin seçtiği ek özellikler (RAM, disk, lisans…).')}</p>
          </div>
          <Button size="sm" onClick={() => setEditingGroup({ name: '', description: '' })}>
            <Plus className="size-4" /> {t('Grup ekle')}</Button>
        </div>

        {groups.rows.length === 0 ? (
          <p className="muted-text text-sm">{t('Henüz seçenek grubu yok.')}</p>
        ) : (
          <div className="space-y-4">
            {(groups.rows ?? []).map((group) => (
              <div key={group.id} className="rounded-lg border border-[var(--border)]">
                <div className="flex flex-wrap items-center gap-2 border-b border-[var(--border)] px-4 py-3">
                  <Layers className="muted-text size-4" />
                  <div className="min-w-0 flex-1">
                    <p className="font-medium">{group.name}</p>
                    {group.description && (
                      <p className="muted-text text-sm">{group.description}</p>
                    )}
                  </div>
                  <Button variant="ghost" size="sm" onClick={() => setEditingGroup({ ...group })}>
                    {t('Düzenle')}</Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      setEditingOption({
                        group_id: group.id,
                        name: '',
                        friendly_name: '',
                        type: 'dropdown',
                        qty_min: 0,
                        qty_max: 0,
                        required: false,
                        hidden: false,
                      })
                    }
                  >
                    <Plus className="size-4" /> {t('Seçenek')}</Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => groups.remove.mutate(group.id)}
                    aria-label={t('{0} grubunu sil', { 0: group.name })}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </div>

                <ul className="divide-y divide-[var(--border)]">
                  {(group.options ?? []).map((option) => (
                      <li key={option.id} className="px-4 py-3">
                        <div className="flex flex-wrap items-center gap-2">
                          <div className="min-w-0 flex-1">
                            <p className="text-sm font-medium">
                              {option.friendly_name || option.name}
                            </p>
                            <p className="muted-text text-xs">
                              {OPTION_TYPES[option.type] ?? option.type}
                              {option.required && t(' · zorunlu')}
                              {option.hidden && t(' · gizli')}
                            </p>
                          </div>
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => setEditingOption({ ...option })}
                          >
                            {t('Düzenle')}</Button>
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() =>
                              setEditingValue({ option_id: option.id, name: '', sort_order: 0 })
                            }
                          >
                            <Plus className="size-4" /> {t('Değer')}</Button>
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => options.remove.mutate(option.id)}
                            aria-label={t('{0} seçeneğini sil', { 0: option.name })}
                          >
                            <Trash2 className="size-4" />
                          </Button>
                        </div>

                        <div className="mt-2 flex flex-wrap gap-2">
                          {(option.values ?? []).map((value) => (
                              <span
                                key={value.id}
                                className="flex items-center gap-1 rounded-full border border-[var(--border)] px-2.5 py-1 text-xs"
                              >
                                {value.name}
                                <button
                                  type="button"
                                  onClick={() => setPricingValue(value)}
                                  className="text-[var(--primary)] hover:underline"
                                >
                                  {t('fiyat')}</button>
                                <button
                                  type="button"
                                  onClick={() => values.remove.mutate(value.id)}
                                  aria-label={t('{0} değerini sil', { 0: value.name })}
                                  className="text-[var(--danger)]"
                                >
                                  ×
                                </button>
                              </span>
                            ))}
                        </div>
                      </li>
                    ))}
                </ul>
              </div>
            ))}
          </div>
        )}
      </CardBody>

      <Modal
        open={!!editingGroup}
        onClose={() => setEditingGroup(null)}
        title={editingGroup?.id ? t('Grubu düzenle') : t('Yeni seçenek grubu')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditingGroup(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={groups.save.isPending}
              onClick={() =>
                editingGroup &&
                groups.save.mutate(editingGroup, { onSuccess: () => setEditingGroup(null) })
              }
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editingGroup && (
          <div className="space-y-4">
            <Field label={t('Grup adı')} htmlFor="cog-name" required>
              <Input
                id="cog-name"
                value={editingGroup.name ?? ''}
                onChange={(event) =>
                  setEditingGroup({ ...editingGroup, name: event.target.value })
                }
              />
            </Field>
            <Field label={t('Açıklama')} htmlFor="cog-desc">
              <Textarea
                id="cog-desc"
                rows={2}
                value={editingGroup.description ?? ''}
                onChange={(event) =>
                  setEditingGroup({ ...editingGroup, description: event.target.value })
                }
              />
            </Field>
          </div>
        )}
      </Modal>

      <Modal
        open={!!editingOption}
        onClose={() => setEditingOption(null)}
        title={editingOption?.id ? t('Seçeneği düzenle') : t('Yeni seçenek')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditingOption(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={options.save.isPending}
              onClick={() =>
                editingOption &&
                options.save.mutate(editingOption, { onSuccess: () => setEditingOption(null) })
              }
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editingOption && (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('Sistem adı')} htmlFor="co-name" required>
                <Input
                  id="co-name"
                  value={editingOption.name ?? ''}
                  onChange={(event) =>
                    setEditingOption({ ...editingOption, name: event.target.value })
                  }
                />
              </Field>
              <Field label={t('Görünen ad')} htmlFor="co-friendly">
                <Input
                  id="co-friendly"
                  value={editingOption.friendly_name ?? ''}
                  onChange={(event) =>
                    setEditingOption({ ...editingOption, friendly_name: event.target.value })
                  }
                />
              </Field>
              <Field label={t('Tip')} htmlFor="co-type">
                <Select
                  id="co-type"
                  value={editingOption.type ?? 'dropdown'}
                  onChange={(event) =>
                    setEditingOption({ ...editingOption, type: event.target.value })
                  }
                >
                  {Object.entries(OPTION_TYPES).map(([key, label]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label={t('Sıra')} htmlFor="co-sort">
                <Input
                  id="co-sort"
                  type="number"
                  value={editingOption.sort_order ?? 0}
                  onChange={(event) =>
                    setEditingOption({ ...editingOption, sort_order: Number(event.target.value) })
                  }
                />
              </Field>
              <Field label={t('En az adet')} htmlFor="co-min" hint={t('Yalnızca adet tipinde')}>
                <Input
                  id="co-min"
                  type="number"
                  value={editingOption.qty_min ?? 0}
                  onChange={(event) =>
                    setEditingOption({ ...editingOption, qty_min: Number(event.target.value) })
                  }
                />
              </Field>
              <Field label={t('En çok adet')} htmlFor="co-max">
                <Input
                  id="co-max"
                  type="number"
                  value={editingOption.qty_max ?? 0}
                  onChange={(event) =>
                    setEditingOption({ ...editingOption, qty_max: Number(event.target.value) })
                  }
                />
              </Field>
            </div>
            <div className="grid gap-2 sm:grid-cols-2">
              <Checkbox
                label={t('Zorunlu')}
                checked={editingOption.required ?? false}
                onChange={(event) =>
                  setEditingOption({ ...editingOption, required: event.target.checked })
                }
              />
              <Checkbox
                label={t('Sipariş formunda gizle')}
                checked={editingOption.hidden ?? false}
                onChange={(event) =>
                  setEditingOption({ ...editingOption, hidden: event.target.checked })
                }
              />
            </div>
          </div>
        )}
      </Modal>

      <Modal
        open={!!editingValue}
        onClose={() => setEditingValue(null)}
        title={t('Seçenek değeri')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditingValue(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={values.save.isPending}
              onClick={() =>
                editingValue &&
                values.save.mutate(editingValue, { onSuccess: () => setEditingValue(null) })
              }
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editingValue && (
          <Field label={t('Değer adı')} htmlFor="cov-name" required>
            <Input
              id="cov-name"
              value={editingValue.name ?? ''}
              onChange={(event) => setEditingValue({ ...editingValue, name: event.target.value })}
            />
          </Field>
        )}
      </Modal>

      <Modal
        open={!!pricingValue}
        onClose={() => setPricingValue(null)}
        title={pricingValue ? t('{0} fiyatları', { 0: pricingValue.name }) : ''}
        size="lg"
      >
        {pricingValue && (
          <PriceMatrix relType="configoption" recordID={pricingValue.id} />
        )}
      </Modal>
    </>
  )
}

/* ------------------------------------------------------------------ */
/* Addons                                                              */
/* ------------------------------------------------------------------ */

interface Addon {
  id: number
  name: string
  description: string
  billing_cycle: string
  taxed: boolean
  show_on_order: boolean
  auto_activate: boolean
  module: string
  product_ids: string[] | null
}

const ADDON_CYCLES = [
  'free',
  'onetime',
  'monthly',
  'quarterly',
  'semiannually',
  'annually',
  'biennially',
  'triennially',
]

export function AddonsPanel() {
  const { rows, loading, save, remove } = useCollection<Addon>('addons', '/admin/addons')
  const [editing, setEditing] = useState<Partial<Addon> | null>(null)
  const [pricing, setPricing] = useState<Addon | null>(null)

  const columns: Column<Addon>[] = [
    {
      key: 'name',
      header: t('Ek hizmet'),
      render: (row) => (
        <div className="min-w-0">
          <p className="font-medium">{row.name}</p>
          <p className="muted-text truncate text-xs">{row.description}</p>
        </div>
      ),
    },
    {
      key: 'billing_cycle',
      header: t('Dönem'),
      render: (row) => <span className="text-sm">{cycleLabel(row.billing_cycle)}</span>,
    },
    {
      key: 'module',
      header: t('Modül'),
      render: (row) => <span className="muted-text text-sm">{row.module || '—'}</span>,
    },
    {
      key: 'show_on_order',
      header: t('Sipariş formu'),
      align: 'right',
      render: (row) =>
        row.show_on_order ? <Badge tone="success">{t('Görünür')}</Badge> : <Badge>{t('Gizli')}</Badge>,
    },
    {
      key: 'actions',
      header: '',
      align: 'right',
      render: (row) => (
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="sm"
            onClick={(event) => {
              event.stopPropagation()
              setPricing(row)
            }}
          >
            {t('Fiyatlar')}</Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={(event) => {
              event.stopPropagation()
              remove.mutate(row.id)
            }}
            aria-label={t('{0} ek hizmetini sil', { 0: row.name })}
          >
            <Trash2 className="size-4" />
          </Button>
        </div>
      ),
    },
  ]

  return (
    <>
      <div className="flex justify-end border-b border-[var(--border)] p-4">
        <Button
          size="sm"
          onClick={() =>
            setEditing({
              name: '',
              description: '',
              billing_cycle: 'monthly',
              taxed: true,
              show_on_order: true,
            })
          }
        >
          <Plus className="size-4" /> {t('Ek hizmet')}</Button>
      </div>

      <DataTable
        columns={columns}
        rows={rows}
        loading={loading}
        rowKey={(row) => row.id}
        onRowClick={(row) => setEditing({ ...row })}
        empty={{
          title: t('Ek hizmet yok'),
          description: t('Yedekleme, SSL, lisans gibi ekstraları burada tanımlayın.'),
        }}
        dense
      />

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Ek hizmeti düzenle') : t('Yeni ek hizmet')}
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
            <Field label={t('Ad')} htmlFor="ad-name" required>
              <Input
                id="ad-name"
                value={editing.name ?? ''}
                onChange={(event) => setEditing({ ...editing, name: event.target.value })}
              />
            </Field>
            <Field label={t('Açıklama')} htmlFor="ad-desc">
              <Textarea
                id="ad-desc"
                rows={2}
                value={editing.description ?? ''}
                onChange={(event) => setEditing({ ...editing, description: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('Faturalama dönemi')} htmlFor="ad-cycle">
                <Select
                  id="ad-cycle"
                  value={editing.billing_cycle ?? 'monthly'}
                  onChange={(event) =>
                    setEditing({ ...editing, billing_cycle: event.target.value })
                  }
                >
                  {ADDON_CYCLES.map((cycle) => (
                    <option key={cycle} value={cycle}>
                      {cycleLabel(cycle)}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label={t('Modül')} htmlFor="ad-module" hint={t('Boşsa elle sağlanır.')}>
                <Input
                  id="ad-module"
                  value={editing.module ?? ''}
                  onChange={(event) => setEditing({ ...editing, module: event.target.value })}
                />
              </Field>
            </div>
            <div className="grid gap-2 sm:grid-cols-3">
              <Checkbox
                label={t('Vergiye tabi')}
                checked={editing.taxed ?? true}
                onChange={(event) => setEditing({ ...editing, taxed: event.target.checked })}
              />
              <Checkbox
                label={t('Sipariş formunda göster')}
                checked={editing.show_on_order ?? true}
                onChange={(event) =>
                  setEditing({ ...editing, show_on_order: event.target.checked })
                }
              />
              <Checkbox
                label={t('Ödeme sonrası otomatik etkinleştir')}
                checked={editing.auto_activate ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, auto_activate: event.target.checked })
                }
              />
            </div>
            {editing.id && (
              <p className="muted-text text-sm">
                {t('Fiyatları listedeki “Fiyatlar” düğmesinden düzenleyin.')}</p>
            )}
          </div>
        )}
      </Modal>

      <Modal
        open={!!pricing}
        onClose={() => setPricing(null)}
        title={pricing ? t('{0} fiyatları', { 0: pricing.name }) : ''}
        size="lg"
      >
        {pricing && <PriceMatrix relType="addon" recordID={pricing.id} />}
      </Modal>
    </>
  )
}

/* ------------------------------------------------------------------ */
/* Promotions                                                          */
/* ------------------------------------------------------------------ */

interface Promotion {
  id: number
  code: string
  type: string
  value: string
  recurring: boolean
  start_date: string | null
  expiration_date: string | null
  max_uses: number
  uses: number
  new_signups: boolean
  existing_clients: boolean
  once_per_client: boolean
  applies_once: boolean
  notes: string
}

const PROMO_TYPES: Record<string, string> = {
  percentage: t('Yüzde indirim'),
  fixed: 'Sabit tutar indirimi',
  price_override: t('Fiyatı sabitle'),
  free_setup: t('Kurulum ücretsiz'),
}

export function PromotionsPanel() {
  const { rows, loading, save, remove } = useCollection<Promotion>(
    'promotions',
    '/admin/promotions',
  )
  const [editing, setEditing] = useState<Partial<Promotion> | null>(null)

  const columns: Column<Promotion>[] = [
    {
      key: 'code',
      header: t('Kod'),
      render: (row) => <span className="font-mono text-sm font-medium">{row.code}</span>,
    },
    {
      key: 'type',
      header: t('Tip'),
      render: (row) => <span className="text-sm">{PROMO_TYPES[row.type] ?? row.type}</span>,
    },
    {
      key: 'value',
      header: t('Değer'),
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm">
          {row.type === 'percentage' ? `%${row.value}` : money(row.value)}
        </span>
      ),
    },
    {
      key: 'uses',
      header: t('Kullanım'),
      align: 'right',
      render: (row) => (
        <span className="tabular text-sm">
          {row.uses}
          {row.max_uses > 0 ? ` / ${row.max_uses}` : ''}
        </span>
      ),
    },
    {
      key: 'expiration_date',
      header: t('Bitiş'),
      align: 'right',
      render: (row) => {
        if (!row.expiration_date) return <span className="muted-text text-sm">{t('Süresiz')}</span>
        const expired = new Date(row.expiration_date).getTime() < Date.now()
        return (
          <Badge tone={expired ? 'danger' : 'success'}>
            {expired ? t('Süresi doldu') : t('Aktif')}
          </Badge>
        )
      },
    },
    {
      key: 'actions',
      header: '',
      align: 'right',
      render: (row) => (
        <Button
          variant="ghost"
          size="sm"
          onClick={(event) => {
            event.stopPropagation()
            remove.mutate(row.id)
          }}
          aria-label={t('{0} promosyonunu sil', { 0: row.code })}
        >
          <Trash2 className="size-4" />
        </Button>
      ),
    },
  ]

  return (
    <>
      <div className="flex justify-end border-b border-[var(--border)] p-4">
        <Button
          size="sm"
          onClick={() =>
            setEditing({
              code: '',
              type: 'percentage',
              value: '0',
              new_signups: true,
              existing_clients: false,
              recurring: false,
              max_uses: 0,
            })
          }
        >
          <Plus className="size-4" /> {t('Promosyon kodu')}</Button>
      </div>

      <DataTable
        columns={columns}
        rows={rows}
        loading={loading}
        rowKey={(row) => row.id}
        onRowClick={(row) =>
          setEditing({
            ...row,
            start_date: row.start_date ? row.start_date.slice(0, 10) : '',
            expiration_date: row.expiration_date ? row.expiration_date.slice(0, 10) : '',
          })
        }
        empty={{ title: t('Promosyon kodu yok') }}
        dense
      />

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Promosyonu düzenle') : t('Yeni promosyon')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() =>
                editing &&
                save.mutate(
                  {
                    ...editing,
                    start_date: editing.start_date ? `${editing.start_date}T00:00:00Z` : null,
                    expiration_date: editing.expiration_date
                      ? `${editing.expiration_date}T00:00:00Z`
                      : null,
                  },
                  { onSuccess: () => setEditing(null) },
                )
              }
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-3">
              <Field label={t('Kod')} htmlFor="pr-code" required>
                <Input
                  id="pr-code"
                  className="font-mono"
                  value={editing.code ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, code: event.target.value.toUpperCase() })
                  }
                />
              </Field>
              <Field label={t('Tip')} htmlFor="pr-type">
                <Select
                  id="pr-type"
                  value={editing.type ?? 'percentage'}
                  onChange={(event) => setEditing({ ...editing, type: event.target.value })}
                >
                  {Object.entries(PROMO_TYPES).map(([key, label]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label={t('Değer')} htmlFor="pr-value">
                <Input
                  id="pr-value"
                  value={editing.value ?? '0'}
                  onChange={(event) => setEditing({ ...editing, value: event.target.value })}
                />
              </Field>
              <Field label={t('Başlangıç')} htmlFor="pr-start">
                <Input
                  id="pr-start"
                  type="date"
                  value={editing.start_date ?? ''}
                  onChange={(event) => setEditing({ ...editing, start_date: event.target.value })}
                />
              </Field>
              <Field label={t('Bitiş')} htmlFor="pr-end">
                <Input
                  id="pr-end"
                  type="date"
                  value={editing.expiration_date ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, expiration_date: event.target.value })
                  }
                />
              </Field>
              <Field label={t('Azami kullanım')} htmlFor="pr-max" hint={t('0 = sınırsız')}>
                <Input
                  id="pr-max"
                  type="number"
                  value={editing.max_uses ?? 0}
                  onChange={(event) =>
                    setEditing({ ...editing, max_uses: Number(event.target.value) })
                  }
                />
              </Field>
            </div>
            <div className="grid gap-2 sm:grid-cols-2">
              <Checkbox
                label={t('Yeni kayıtlarda geçerli')}
                checked={editing.new_signups ?? true}
                onChange={(event) =>
                  setEditing({ ...editing, new_signups: event.target.checked })
                }
              />
              <Checkbox
                label={t('Mevcut müşterilerde geçerli')}
                checked={editing.existing_clients ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, existing_clients: event.target.checked })
                }
              />
              <Checkbox
                label={t('Yenilemelerde de uygulansın')}
                checked={editing.recurring ?? false}
                onChange={(event) => setEditing({ ...editing, recurring: event.target.checked })}
              />
              <Checkbox
                label={t('Müşteri başına bir kez')}
                checked={editing.once_per_client ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, once_per_client: event.target.checked })
                }
              />
            </div>
            <Field label={t('Not')} htmlFor="pr-notes">
              <Textarea
                id="pr-notes"
                rows={2}
                value={editing.notes ?? ''}
                onChange={(event) => setEditing({ ...editing, notes: event.target.value })}
              />
            </Field>
          </div>
        )}
      </Modal>
    </>
  )
}

/* ------------------------------------------------------------------ */
/* TLDs                                                                */
/* ------------------------------------------------------------------ */

interface TLDPrice {
  id?: number
  currency_id: number
  years: number
  register: string
  transfer: string
  renew: string
}

interface TLD {
  id: number
  extension: string
  registrar: string
  sort_order: number
  allow_register: boolean
  allow_transfer: boolean
  allow_renew: boolean
  id_protection: boolean
  dns_management: boolean
  group: string
  prices: TLDPrice[] | null
}

export function TLDsPanel() {
  const toast = useToast()
  const { rows, loading, save, remove, invalidate } = useCollection<TLD>('tlds', '/admin/tlds')
  const currencies = useCurrencies()
  const [editing, setEditing] = useState<Partial<TLD> | null>(null)
  const [pricing, setPricing] = useState<TLD | null>(null)
  const [importOpen, setImportOpen] = useState(false)
  const [importForm, setImportForm] = useState({ registrar: '', markup_percent: '0' })

  const { data: registrars } = useQuery({
    queryKey: ['admin', 'modules', 'registrar'],
    queryFn: () =>
      fetchData<{ name: string; display_name: string }[]>('/admin/modules', {
        kind: 'registrar',
      }),
  })

  const importPricing = useMutation({
    mutationFn: () =>
      api.post<{ imported: number }>('/admin/tlds/import-pricing', {
        registrar: importForm.registrar,
        markup_percent: importForm.markup_percent,
      }),
    onSuccess: ({ data }) => {
      toast.success(t('Fiyat listesi aktarıldı'), t('{0} uzantı güncellendi.', { 0: data.imported }))
      setImportOpen(false)
      invalidate()
    },
    onError: (error) =>
      toast.error(t('Aktarılamadı'), error instanceof ApiError ? error.message : ''),
  })

  const columns: Column<TLD>[] = [
    {
      key: 'extension',
      header: t('Uzantı'),
      render: (row) => <span className="font-mono text-sm font-medium">{row.extension}</span>,
    },
    {
      key: 'registrar',
      header: t('Kayıt firması'),
      render: (row) => <span className="text-sm">{row.registrar || '—'}</span>,
    },
    {
      key: 'group',
      header: t('Grup'),
      render: (row) => <span className="muted-text text-sm">{row.group || '—'}</span>,
    },
    {
      key: 'ops',
      header: t('İzinler'),
      render: (row) => (
        <div className="flex gap-1">
          {row.allow_register && <Badge tone="success">{t('Kayıt')}</Badge>}
          {row.allow_transfer && <Badge tone="info">{t('Transfer')}</Badge>}
          {row.allow_renew && <Badge tone="neutral">{t('Yenileme')}</Badge>}
        </div>
      ),
    },
    {
      key: 'actions',
      header: '',
      align: 'right',
      render: (row) => (
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="sm"
            onClick={(event) => {
              event.stopPropagation()
              setPricing(row)
            }}
          >
            {t('Fiyatlar')}</Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={(event) => {
              event.stopPropagation()
              remove.mutate(row.id)
            }}
            aria-label={t('{0} uzantısını sil', { 0: row.extension })}
          >
            <Trash2 className="size-4" />
          </Button>
        </div>
      ),
    },
  ]

  return (
    <>
      <div className="flex flex-wrap justify-end gap-2 border-b border-[var(--border)] p-4">
        <Button variant="secondary" size="sm" onClick={() => setImportOpen(true)}>
          <DownloadCloud className="size-4" /> {t('Kayıt firmasından fiyat aktar')}</Button>
        <Button
          size="sm"
          onClick={() =>
            setEditing({
              extension: '.',
              registrar: '',
              allow_register: true,
              allow_transfer: true,
              allow_renew: true,
              group: '',
            })
          }
        >
          <Plus className="size-4" /> {t('Uzantı ekle')}</Button>
      </div>

      <DataTable
        columns={columns}
        rows={rows}
        loading={loading}
        rowKey={(row) => row.id}
        onRowClick={(row) => setEditing({ ...row })}
        empty={{
          title: t('Alan adı uzantısı yok'),
          description: t('Satmak istediğiniz uzantıları ekleyin veya firmadan aktarın.'),
        }}
        dense
      />

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('{0} ayarları', { 0: editing.extension }) : t('Yeni uzantı')}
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
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('Uzantı')} htmlFor="tld-ext" required hint={t('Nokta ile: .com.tr')}>
                <Input
                  id="tld-ext"
                  className="font-mono"
                  value={editing.extension ?? ''}
                  onChange={(event) => setEditing({ ...editing, extension: event.target.value })}
                />
              </Field>
              <Field label={t('Kayıt firması')} htmlFor="tld-registrar">
                <Select
                  id="tld-registrar"
                  value={editing.registrar ?? ''}
                  onChange={(event) => setEditing({ ...editing, registrar: event.target.value })}
                >
                  <option value="">{t('Elle yönetilir')}</option>
                  {(registrars ?? []).map((module) => (
                    <option key={module.name} value={module.name}>
                      {module.display_name}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label={t('Grup')} htmlFor="tld-group" hint={t('Örn. populer, tr, genel')}>
                <Input
                  id="tld-group"
                  value={editing.group ?? ''}
                  onChange={(event) => setEditing({ ...editing, group: event.target.value })}
                />
              </Field>
              <Field label={t('Sıra')} htmlFor="tld-sort">
                <Input
                  id="tld-sort"
                  type="number"
                  value={editing.sort_order ?? 0}
                  onChange={(event) =>
                    setEditing({ ...editing, sort_order: Number(event.target.value) })
                  }
                />
              </Field>
            </div>
            <div className="grid gap-2 sm:grid-cols-2">
              <Checkbox
                label={t('Kayda açık')}
                checked={editing.allow_register ?? true}
                onChange={(event) =>
                  setEditing({ ...editing, allow_register: event.target.checked })
                }
              />
              <Checkbox
                label={t('Transfere açık')}
                checked={editing.allow_transfer ?? true}
                onChange={(event) =>
                  setEditing({ ...editing, allow_transfer: event.target.checked })
                }
              />
              <Checkbox
                label={t('Yenilemeye açık')}
                checked={editing.allow_renew ?? true}
                onChange={(event) =>
                  setEditing({ ...editing, allow_renew: event.target.checked })
                }
              />
              <Checkbox
                label={t('Gizlilik koruması sunulur')}
                checked={editing.id_protection ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, id_protection: event.target.checked })
                }
              />
              <Checkbox
                label={t('DNS yönetimi sunulur')}
                checked={editing.dns_management ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, dns_management: event.target.checked })
                }
              />
            </div>
          </div>
        )}
      </Modal>

      <Modal
        open={!!pricing}
        onClose={() => setPricing(null)}
        title={pricing ? t('{0} fiyatları', { 0: pricing.extension }) : ''}
        size="lg"
      >
        {pricing && (
          <TLDPriceEditor
            tld={pricing}
            currencies={currencies.data ?? []}
            onSaved={() => {
              invalidate()
              setPricing(null)
            }}
          />
        )}
      </Modal>

      <Modal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('Kayıt firmasından fiyat aktar')}
        description={t('Firmanın toptan listesi çekilir, üzerine kâr marjı eklenir.')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setImportOpen(false)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={importPricing.isPending}
              disabled={!importForm.registrar}
              onClick={() => importPricing.mutate()}
            >
              {t('Aktar')}</Button>
          </div>
        }
      >
        <div className="space-y-4">
          <Field label={t('Kayıt firması')} htmlFor="imp-registrar" required>
            <Select
              id="imp-registrar"
              value={importForm.registrar}
              onChange={(event) =>
                setImportForm({ ...importForm, registrar: event.target.value })
              }
            >
              <option value="">{t('Seçiniz…')}</option>
              {(registrars ?? []).map((module) => (
                <option key={module.name} value={module.name}>
                  {module.display_name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t('Kâr marjı (%)')} htmlFor="imp-markup">
            <Input
              id="imp-markup"
              value={importForm.markup_percent}
              onChange={(event) =>
                setImportForm({ ...importForm, markup_percent: event.target.value })
              }
            />
          </Field>
        </div>
      </Modal>
    </>
  )
}

/** TLDPriceEditor edits register/transfer/renew prices per currency and term. */
function TLDPriceEditor({
  tld,
  currencies,
  onSaved,
}: {
  tld: TLD
  currencies: Currency[]
  onSaved: () => void
}) {
  const toast = useToast()
  const [rows, setRows] = useState<TLDPrice[]>(
    tld.prices && tld.prices.length > 0
      ? (tld.prices ?? []).map((price) => ({ ...price }))
      : currencies.map((currency) => ({
          currency_id: currency.id,
          years: 1,
          register: '-1',
          transfer: '-1',
          renew: '-1',
        })),
  )

  const save = useMutation({
    mutationFn: () => api.post(`/admin/tlds/${tld.id}/prices`, { prices: rows }),
    onSuccess: () => {
      toast.success(t('Fiyatlar kaydedildi'))
      onSaved()
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const set = (index: number, key: keyof TLDPrice, value: string | number) =>
    setRows((current) => current.map((row, i) => (i === index ? { ...row, [key]: value } : row)))

  return (
    <div className="space-y-3">
      <p className="muted-text text-sm">
        <code>-1</code> {t('yazılan işlem o uzantı için satışa kapalıdır.')}</p>
      <div className="overflow-x-auto">
        <table className="w-full min-w-max text-sm">
          <thead>
            <tr className="border-b border-[var(--border)] text-left">
              <th className="data-label py-2 pr-3">{t('Para birimi')}</th>
              <th className="data-label py-2 pr-3">{t('Yıl')}</th>
              <th className="data-label py-2 pr-3">{t('Kayıt')}</th>
              <th className="data-label py-2 pr-3">{t('Transfer')}</th>
              <th className="data-label py-2 pr-3">{t('Yenileme')}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {rows.map((row, index) => (
              <tr key={`${row.currency_id}-${row.years}-${index}`} className="border-b border-[var(--border)]">
                <td className="py-2 pr-3">
                  <label htmlFor={`tp-cur-${index}`} className="sr-only">
                    {index + 1}{t('. satır para birimi')}</label>
                  <Select
                    id={`tp-cur-${index}`}
                    className="w-28"
                    value={String(row.currency_id)}
                    onChange={(event) => set(index, 'currency_id', Number(event.target.value))}
                  >
                    {currencies.map((currency) => (
                      <option key={currency.id} value={currency.id}>
                        {currency.code}
                      </option>
                    ))}
                  </Select>
                </td>
                <td className="py-2 pr-3">
                  <label htmlFor={`tp-yr-${index}`} className="sr-only">
                    {index + 1}{t('. satır yıl')}</label>
                  <Input
                    id={`tp-yr-${index}`}
                    className="w-16"
                    type="number"
                    min={1}
                    value={row.years}
                    onChange={(event) => set(index, 'years', Number(event.target.value))}
                  />
                </td>
                {(['register', 'transfer', 'renew'] as const).map((key) => (
                  <td key={key} className="py-2 pr-3">
                    <label htmlFor={`tp-${key}-${index}`} className="sr-only">
                      {index + 1}{t('. satır')}{' '}{key}
                    </label>
                    <Input
                      id={`tp-${key}-${index}`}
                      className="w-24"
                      value={row[key]}
                      onChange={(event) => set(index, key, event.target.value)}
                    />
                  </td>
                ))}
                <td className="py-2">
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => setRows(rows.filter((_, i) => i !== index))}
                    aria-label={t('{0}. fiyat satırını sil', { 0: index + 1 })}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="flex gap-2">
        <Button
          variant="secondary"
          size="sm"
          onClick={() =>
            setRows([
              ...rows,
              {
                currency_id: currencies[0]?.id ?? 0,
                years: (rows.at(-1)?.years ?? 0) + 1,
                register: '-1',
                transfer: '-1',
                renew: '-1',
              },
            ])
          }
        >
          <Plus className="size-4" /> {t('Satır ekle')}</Button>
        <Button size="sm" loading={save.isPending} onClick={() => save.mutate()}>
          {t('Kaydet')}</Button>
      </div>
    </div>
  )
}
