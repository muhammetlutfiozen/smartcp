import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Package, Trash2 } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { BundlesPanel } from './Bundles'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { useAuth } from '@/hooks/useAuth'
import { money } from '@/lib/format'
import {
  Badge, Button, Card, Checkbox, Field, Input, Modal, Select, Tabs, Textarea, useToast,
} from '@/components/ui'
import {
  AddonsPanel, ConfigOptionsPanel, PriceMatrix, PromotionsPanel, TLDsPanel,
} from './Catalogue'
import { t } from '@/i18n'

interface Product {
  id: number
  name: string
  type: string
  hidden: boolean
  retired: boolean
  featured: boolean
  module: string
  group_id: number
  sort_order: number
  group?: { name: string }
  prices?: { currency_id: number; monthly: string; annually: string }[]
}

interface Group {
  id: number
  name: string
  hidden: boolean
  sort_order: number
}

export default function AdminProducts() {
  const [tab, setTab] = useTabParam('products')

  return (
    <>
      <PageHeader
        title={t('Katalog')}
        description={t('Paketler, grupları, yapılandırılabilir seçenekler, ek hizmetler ve fiyatlar.')}
      />
      <Card>
        <Tabs
          tabs={[
            { id: 'products', label: t('Ürünler') },
            { id: 'groups', label: t('Ürün grupları') },
            { id: 'options', label: t('Yapılandırılabilir seçenekler') },
            { id: 'addons', label: t('Ek hizmetler') },
            { id: 'promotions', label: t('Promosyonlar') },
            { id: 'bundles', label: t('Paketler') },
            { id: 'tlds', label: t('Alan adı uzantıları') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'products' && <ProductList />}
        {tab === 'groups' && <GroupList />}
        {tab === 'options' && <ConfigOptionsPanel />}
        {tab === 'addons' && <AddonsPanel />}
        {tab === 'promotions' && <PromotionsPanel />}
        {tab === 'bundles' && <BundlesPanel />}
        {tab === 'tlds' && <TLDsPanel />}
      </Card>
    </>
  )
}

function ProductList() {
  const { can } = useAuth()
  const toast = useToast()
  const queryClient = useQueryClient()
  const state = useListState('sort_order')
  const [editing, setEditing] = useState<Partial<Product> | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<Product | null>(null)
  const { rows, meta, loading } = useList<Product>('admin-products', '/admin/products', state)

  const remove = useMutation({
    mutationFn: (productID: number) => api.delete(`/admin/products/${productID}`),
    onSuccess: () => {
      toast.success(t('Ürün silindi'))
      void queryClient.invalidateQueries({ queryKey: ['admin-products'] })
      setConfirmDelete(null)
    },
    onError: (error) =>
      toast.error(t('Ürün silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  const columns: Column<Product>[] = [
    {
      key: 'name',
      header: t('Ürün'),
      sortable: true,
      render: (row) => (
        <div className="min-w-0">
          <p className="truncate font-medium">{row.name}</p>
          <p className="muted-text truncate text-xs">{row.group?.name}</p>
        </div>
      ),
    },
    {
      key: 'module',
      header: t('Modül'),
      render: (row) => <span className="font-mono text-xs">{row.module || 'manual'}</span>,
    },
    {
      key: 'price',
      header: t('Aylık'),
      align: 'right',
      render: (row) => {
        const price = row.prices?.[0]
        return (
          <span className="tabular text-sm">
            {price && Number(price.monthly) >= 0 ? money(price.monthly) : '—'}
          </span>
        )
      },
    },
    {
      key: 'flags',
      header: t('Durum'),
      align: 'right',
      render: (row) => (
        <div className="flex justify-end gap-1">
          {row.featured && <Badge tone="brand">{t('Öne çıkan')}</Badge>}
          {row.hidden && <Badge tone="neutral">{t('Gizli')}</Badge>}
          {row.retired && <Badge tone="warning">{t('Emekli')}</Badge>}
          {!row.hidden && !row.retired && <Badge tone="success">{t('Satışta')}</Badge>}
        </div>
      ),
    },
    {
      key: 'actions',
      header: '',
      align: 'right',
      render: (row) =>
        can('products.manage') ? (
          <Button
            variant="ghost"
            size="sm"
            onClick={(event) => {
              event.stopPropagation()
              setConfirmDelete(row)
            }}
            aria-label={t('{0} ürününü sil', { 0: row.name })}
          >
            <Trash2 className="size-4" />
          </Button>
        ) : null,
    },
  ]

  return (
    <>
      <div className="flex flex-wrap gap-3 border-b border-[var(--border)] p-4">
        <div className="min-w-[16rem] flex-1">
          <label htmlFor="product-search" className="sr-only">
            {t('Ürün ara')}</label>
          <Input
            id="product-search"
            type="search"
            placeholder={t('Ürün adı…')}
            value={state.search}
            onChange={(event) => state.setSearch(event.target.value)}
          />
        </div>
        {can('products.manage') && (
          <Button onClick={() => setEditing({ type: 'hostingaccount', module: 'manual' })}>
            <Plus className="size-4" />
            {t('Yeni ürün')}</Button>
        )}
      </div>

      <DataTable
        columns={columns}
        rows={rows}
        loading={loading}
        meta={meta}
        onPageChange={state.setPage}
        sort={state.sort}
        onSortChange={state.setSort}
        rowKey={(row) => row.id}
        onRowClick={can('products.manage') ? setEditing : undefined}
        empty={{
          title: t('Ürün yok'),
          description: t('İlk ürününüzü ekleyerek satışa başlayın.'),
        }}
      />

      <ProductModal
        product={editing}
        onClose={() => setEditing(null)}
        onSaved={() => {
          setEditing(null)
          void queryClient.invalidateQueries({ queryKey: ['admin-products'] })
        }}
      />

      <Modal
        open={!!confirmDelete}
        onClose={() => setConfirmDelete(null)}
        title={t('Ürünü sil')}
        description={
          confirmDelete
            ? t('{0} katalogdan kaldırılacak. Bu ürüne bağlı mevcut hizmetler etkilenmez.', { 0: confirmDelete.name })
            : undefined
        }
        footer={
          confirmDelete && (
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setConfirmDelete(null)}>
                {t('Vazgeç')}</Button>
              <Button
                variant="danger"
                loading={remove.isPending}
                onClick={() => remove.mutate(confirmDelete.id)}
              >
                {t('Sil')}</Button>
            </div>
          )
        }
      >
        <p className="text-sm">
          {t('Ürünü tamamen silmek yerine')}{' '}<strong>{t('emekliye ayırmayı')}</strong> {t('tercih edebilirsiniz: yeni satış yapılmaz, mevcut kayıtlar korunur.')}</p>
      </Modal>
    </>
  )
}

function ProductModal({
  product, onClose, onSaved,
}: {
  product: Partial<Product> | null
  onClose: () => void
  onSaved: () => void
}) {
  const toast = useToast()
  const [form, setForm] = useState<Record<string, unknown>>({})
  const [seeded, setSeeded] = useState<number | null>(null)

  const { data: groups } = useQuery({
    queryKey: ['admin', 'product-groups-select'],
    queryFn: async () => {
      const envelope = await api.get<Group[]>('/admin/product-groups', { per_page: 100 })
      return envelope.data
    },
    enabled: !!product,
  })

  const { data: modules } = useQuery({
    queryKey: ['admin', 'modules', 'server'],
    queryFn: () => fetchData<{ name: string; display_name: string }[]>('/admin/modules', { kind: 'server' }),
    enabled: !!product,
  })

  if (product && seeded !== (product.id ?? 0)) {
    setForm({ ...product })
    setSeeded(product.id ?? 0)
  }

  const save = useMutation({
    mutationFn: () => api.post('/admin/products', form),
    onSuccess: () => {
      toast.success(t('Ürün kaydedildi'))
      onSaved()
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  if (!product) return null

  return (
    <Modal
      open={!!product}
      onClose={onClose}
      title={product.id ? t('Ürünü düzenle') : t('Yeni ürün')}
      size="lg"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            {t('Vazgeç')}</Button>
          <Button onClick={() => save.mutate()} loading={save.isPending}>
            {t('Kaydet')}</Button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label={t('Ürün adı')} htmlFor="prod-name" required>
          <Input
            id="prod-name"
            value={(form.name as string) ?? ''}
            onChange={(event) => setForm({ ...form, name: event.target.value })}
          />
        </Field>

        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t('Grup')} htmlFor="prod-group" required>
            <Select
              id="prod-group"
              value={String(form.group_id ?? '')}
              onChange={(event) => setForm({ ...form, group_id: Number(event.target.value) })}
            >
              <option value="">{t('Seçiniz…')}</option>
              {groups?.map((group) => (
                <option key={group.id} value={group.id}>
                  {group.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t('Ürün tipi')} htmlFor="prod-type" required>
            <Select
              id="prod-type"
              value={(form.type as string) ?? 'hostingaccount'}
              onChange={(event) => setForm({ ...form, type: event.target.value })}
            >
              <option value="hostingaccount">{t('Paylaşımlı hosting')}</option>
              <option value="reselleraccount">{t('Bayi hesabı')}</option>
              <option value="server">{t('Sunucu / VPS')}</option>
              <option value="other">{t('Diğer')}</option>
            </Select>
          </Field>
        </div>

        <Field label={t('Sağlama modülü')} htmlFor="prod-module" hint={t('Otomatik kurulum yapılmayacaksa \'Manuel Kurulum\' seçin.')}>
          <Select
            id="prod-module"
            value={(form.module as string) ?? 'manual'}
            onChange={(event) => setForm({ ...form, module: event.target.value })}
          >
            {modules?.map((module) => (
              <option key={module.name} value={module.name}>
                {module.display_name}
              </option>
            ))}
          </Select>
        </Field>

        <Field label={t('Kısa açıklama')} htmlFor="prod-short">
          <Input
            id="prod-short"
            value={(form.short_description as string) ?? ''}
            onChange={(event) => setForm({ ...form, short_description: event.target.value })}
          />
        </Field>

        <Field label={t('Açıklama')} htmlFor="prod-desc">
          <Textarea
            id="prod-desc"
            value={(form.description as string) ?? ''}
            onChange={(event) => setForm({ ...form, description: event.target.value })}
          />
        </Field>

        <Field label={t('Otomatik kurulum')} htmlFor="prod-setup">
          <Select
            id="prod-setup"
            value={(form.auto_setup as string) ?? 'payment'}
            onChange={(event) => setForm({ ...form, auto_setup: event.target.value })}
          >
            <option value="off">{t('Kapalı (elle kurulum)')}</option>
            <option value="order">{t('Sipariş verilir verilmez')}</option>
            <option value="payment">{t('İlk ödeme alındığında')}</option>
            <option value="manual">{t('Yönetici onayından sonra')}</option>
          </Select>
        </Field>

        <div className="space-y-2 border-t border-[var(--border)] pt-4">
          <Checkbox
            label={t('KDV uygula')}
            checked={(form.taxed as boolean) ?? true}
            onChange={(event) => setForm({ ...form, taxed: event.target.checked })}
          />
          <Checkbox
            label={t('Öne çıkar')}
            description={t('Mağazada vurgulanır.')}
            checked={(form.featured as boolean) ?? false}
            onChange={(event) => setForm({ ...form, featured: event.target.checked })}
          />
          <Checkbox
            label={t('Gizle')}
            description={t('Sipariş formunda listelenmez.')}
            checked={(form.hidden as boolean) ?? false}
            onChange={(event) => setForm({ ...form, hidden: event.target.checked })}
          />
          <Checkbox
            label={t('Emekliye ayır')}
            description={t('Yeni satış yapılmaz, mevcut hizmetler devam eder.')}
            checked={(form.retired as boolean) ?? false}
            onChange={(event) => setForm({ ...form, retired: event.target.checked })}
          />
        </div>

        {product.id ? (
          <div className="space-y-2 border-t border-[var(--border)] pt-4">
            <h4 className="text-sm font-semibold">{t('Fiyatlandırma')}</h4>
            <PriceMatrix relType="product" recordID={product.id} />
          </div>
        ) : (
          <p className="muted-text text-xs">
            {t('Fiyatlandırma, ürün kaydedildikten sonra bu ekranda açılır.')}</p>
        )}
      </div>
    </Modal>
  )
}

function GroupList() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<Partial<Group> | null>(null)

  const { data } = useQuery({
    queryKey: ['admin', 'product-groups'],
    queryFn: async () => {
      const envelope = await api.get<Group[]>('/admin/product-groups', { per_page: 100 })
      return envelope.data
    },
  })

  const save = useMutation({
    mutationFn: () => api.post('/admin/product-groups', editing),
    onSuccess: () => {
      toast.success(t('Grup kaydedildi'))
      setEditing(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'product-groups'] })
    },
  })

  const remove = useMutation({
    mutationFn: (groupID: number) => api.delete(`/admin/product-groups/${groupID}`),
    onSuccess: () => {
      toast.success(t('Grup silindi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'product-groups'] })
    },
    onError: (error) =>
      toast.error(t('Grup silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      <div className="flex justify-end border-b border-[var(--border)] p-4">
        <Button onClick={() => setEditing({ name: '' })}>
          <Plus className="size-4" />
          {t('Yeni grup')}</Button>
      </div>
      <ul className="divide-y divide-[var(--border)]">
        {data?.map((group) => (
          <li key={group.id} className="flex items-center gap-3 px-5 py-3">
            <Package className="muted-text size-4" />
            <span className="flex-1 font-medium">{group.name}</span>
            {group.hidden && <Badge tone="neutral">{t('Gizli')}</Badge>}
            <Button variant="ghost" size="sm" onClick={() => setEditing(group)}>
              {t('Düzenle')}</Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => remove.mutate(group.id)}
              aria-label={t('{0} grubunu sil', { 0: group.name })}
            >
              <Trash2 className="size-4" />
            </Button>
          </li>
        ))}
        {data?.length === 0 && (
          <li className="muted-text px-5 py-8 text-center text-sm">{t('Grup yok.')}</li>
        )}
      </ul>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Grubu düzenle') : t('Yeni ürün grubu')}
        footer={
          <>
            <Button variant="ghost" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button onClick={() => save.mutate()} loading={save.isPending}>
              {t('Kaydet')}</Button>
          </>
        }
      >
        <div className="space-y-4">
          <Field label={t('Grup adı')} htmlFor="group-name" required>
            <Input
              id="group-name"
              value={editing?.name ?? ''}
              onChange={(event) => setEditing({ ...editing, name: event.target.value })}
            />
          </Field>
          <Checkbox
            label={t('Gizle')}
            checked={editing?.hidden ?? false}
            onChange={(event) => setEditing({ ...editing, hidden: event.target.checked })}
          />
        </div>
      </Modal>
    </>
  )
}
