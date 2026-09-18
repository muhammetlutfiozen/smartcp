import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ShoppingCart, Tag, Trash2 } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  EmptyState,
  Field,
  Input,
  LoadingBlock,
  Textarea,
  useToast,
} from '@/components/ui'
import { ApiError, api, fetchData } from '@/lib/api'
import { money } from '@/lib/format'
import { cycleLabel } from '@/lib/status'
import { apiItems, useCart, type CartItem } from '@/hooks/useCart'
import { t } from '@/i18n'

interface CartLine {
  item: CartItem
  description: string
  setup: string
  recurring: string
  amount: string
  taxed: boolean
  cycle: string
}

interface CartTotals {
  lines: CartLine[]
  subtotal: string
  discount: string
  tax: string
  tax2: string
  tax_rate: string
  total: string
  currency: string
  promo_valid: boolean
  promo_message?: string
  group_discount: string
  group_discount_rate: string
}

interface Gateway {
  module: string
  display_name: string
  type: string
  instructions: string
}

export default function ClientCart() {
  const cart = useCart()
  const navigate = useNavigate()
  const toast = useToast()

  const [promo, setPromo] = useState('')
  const [appliedPromo, setAppliedPromo] = useState('')
  const [gateway, setGateway] = useState('')
  const [notes, setNotes] = useState('')

  const { data: gateways } = useQuery({
    queryKey: ['store', 'gateways'],
    queryFn: () => fetchData<Gateway[]>('/store/gateways'),
  })

  // The basket is priced server-side so tax, group discounts and promotions
  // match exactly what the order will charge.
  const preview = useQuery({
    queryKey: ['store', 'cart-preview', cart.items, appliedPromo],
    queryFn: () =>
      api
        .post<CartTotals>('/store/cart/preview', {
          items: apiItems(cart.items),
          promo_code: appliedPromo,
        })
        .then((envelope) => envelope.data),
    enabled: cart.items.length > 0,
  })

  useEffect(() => {
    if (!gateway && gateways && gateways.length > 0) setGateway(gateways[0].module)
  }, [gateways, gateway])

  const checkout = useMutation({
    mutationFn: () =>
      api.post<{ order: { id: number }; invoice: { id: number } }>('/client/orders', {
        items: apiItems(cart.items),
        promo_code: appliedPromo,
        payment_method: gateway,
        notes,
      }),
    onSuccess: ({ data }) => {
      cart.clear()
      toast.success(t('Siparişiniz alındı'), t('Ödeme adımına yönlendiriliyorsunuz.'))
      navigate(`/panel/invoices/${data.invoice.id}`)
    },
    onError: (error) =>
      toast.error(t('Sipariş oluşturulamadı'), error instanceof ApiError ? error.message : ''),
  })

  if (cart.items.length === 0) {
    return (
      <>
        <PageHeader title={t('Sepetim')} />
        <Card className="p-6">
          <EmptyState
            icon={<ShoppingCart className="size-6" />}
            title={t('Sepetiniz boş')}
            description={t('Mağazadan bir paket veya alan adı ekleyin.')}
            action={
              <Button onClick={() => navigate('/panel/store')}>{t('Mağazaya git')}</Button>
            }
          />
        </Card>
      </>
    )
  }

  const totals = preview.data
  const selected = gateways?.find((item) => item.module === gateway)

  return (
    <>
      <PageHeader
        title={t('Sepetim')}
        description={`${cart.items.length} kalem`}
        breadcrumb={
          <Link to="/panel/store" className="hover:underline">
            {t('← Alışverişe devam et')}</Link>
        }
      />

      <div className="grid gap-6 lg:grid-cols-[1fr_22rem]">
        <div className="space-y-6">
          <Card>
            <CardHeader title={t('Kalemler')} />
            <ul className="divide-y divide-[var(--border)]">
              {(cart.items ?? []).map((item, index) => {
                const line = totals?.lines?.[index]
                return (
                  <li key={index} className="flex flex-wrap items-center gap-3 px-5 py-4">
                    <div className="min-w-0 flex-1">
                      <p className="font-medium">
                        {line?.description || item.label || t('Kalem')}
                      </p>
                      <p className="muted-text text-sm">
                        {item.domain && `${item.domain} · `}
                        {item.billing_cycle && cycleLabel(item.billing_cycle)}
                        {item.years ? t(' · {0} yıl', { 0: item.years }) : ''}
                        {(item.addons?.length ?? 0) > 0 &&
                          t(' · {0} ek hizmet', { 0: item.addons?.length })}
                      </p>
                    </div>
                    {line && (
                      <div className="text-right">
                        <p className="tabular font-medium">
                          {money(line.amount, totals?.currency)}
                        </p>
                        {Number.parseFloat(line.setup) > 0 && (
                          <p className="muted-text text-xs">
                            {t('kurulum')}{' '}{money(line.setup, totals?.currency)}
                          </p>
                        )}
                      </div>
                    )}
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => cart.removeAt(index)}
                      aria-label={t('Kalemi sepetten çıkar')}
                    >
                      <Trash2 className="size-4" />
                    </Button>
                  </li>
                )
              })}
            </ul>
          </Card>

          <Card>
            <CardHeader title={t('Ödeme yöntemi')} />
            <CardBody className="space-y-2">
              {(gateways ?? []).length === 0 ? (
                <p className="muted-text text-sm">
                  {t('Tanımlı ödeme yöntemi yok. Lütfen destek ekibiyle iletişime geçin.')}</p>
              ) : (
                (gateways ?? []).map((item) => (
                  <label
                    key={item.module}
                    className={
                      gateway === item.module
                        ? 'flex cursor-pointer items-start gap-3 rounded-lg border-2 border-[var(--primary)] p-3'
                        : 'flex cursor-pointer items-start gap-3 rounded-lg border border-[var(--border)] p-3 hover:bg-[var(--muted)]'
                    }
                  >
                    <input
                      type="radio"
                      name="gateway"
                      className="mt-1 accent-[var(--primary)]"
                      checked={gateway === item.module}
                      onChange={() => setGateway(item.module)}
                    />
                    <span className="min-w-0">
                      <span className="block text-sm font-medium">{item.display_name}</span>
                      {item.type === 'offline' && (
                        <span className="muted-text block text-xs">
                          {t('Havale/EFT — talimatlar faturada gösterilir.')}</span>
                      )}
                    </span>
                  </label>
                ))
              )}
              {selected?.instructions && (
                <p className="muted-text rounded-lg bg-[var(--surface-2)] p-3 text-sm">
                  {selected.instructions}
                </p>
              )}
            </CardBody>
          </Card>

          <Card>
            <CardHeader title={t('Sipariş notu')} description={t('İsteğe bağlı.')} />
            <CardBody>
              <Field label={t('Not')} htmlFor="order-notes">
                <Textarea
                  id="order-notes"
                  rows={3}
                  value={notes}
                  onChange={(event) => setNotes(event.target.value)}
                />
              </Field>
            </CardBody>
          </Card>
        </div>

        <div>
          <Card className="lg:sticky lg:top-20">
            <CardHeader title={t('Sipariş özeti')} />
            <CardBody className="space-y-4">
              <form
                className="flex gap-2"
                onSubmit={(event) => {
                  event.preventDefault()
                  setAppliedPromo(promo.trim())
                }}
              >
                <div className="flex-1">
                  <label htmlFor="promo" className="sr-only">
                    {t('Promosyon kodu')}</label>
                  <Input
                    id="promo"
                    value={promo}
                    placeholder={t('Promosyon kodu')}
                    onChange={(event) => setPromo(event.target.value.toUpperCase())}
                  />
                </div>
                <Button type="submit" variant="secondary">
                  <Tag className="size-4" /> {t('Uygula')}</Button>
              </form>

              {appliedPromo && totals && (
                <Badge tone={totals.promo_valid ? 'success' : 'danger'}>
                  {totals.promo_valid
                    ? t('{0} uygulandı', { 0: appliedPromo })
                    : totals.promo_message || t('Kod geçersiz')}
                </Badge>
              )}

              {preview.isLoading ? (
                <LoadingBlock rows={4} />
              ) : totals ? (
                <dl className="space-y-2 text-sm">
                  <Row label={t('Ara toplam')} value={money(totals.subtotal, totals.currency)} />
                  {Number.parseFloat(totals.discount) > 0 && (
                    <Row
                      label={t('İndirim')}
                      value={`− ${money(totals.discount, totals.currency)}`}
                    />
                  )}
                  {Number.parseFloat(totals.tax) > 0 && (
                    <Row
                      label={t('Vergi (%{0})', { 0: totals.tax_rate })}
                      value={money(totals.tax, totals.currency)}
                    />
                  )}
                  {Number.parseFloat(totals.tax2) > 0 && (
                    <Row label={t('Vergi 2')} value={money(totals.tax2, totals.currency)} />
                  )}
                  <div className="flex justify-between border-t border-[var(--border)] pt-2 text-base font-semibold">
                    <dt>{t('Toplam')}</dt>
                    <dd className="tabular">{money(totals.total, totals.currency)}</dd>
                  </div>
                </dl>
              ) : (
                <p className="text-sm text-[var(--danger)]">
                  {preview.error instanceof ApiError
                    ? preview.error.message
                    : t('Sepet hesaplanamadı.')}
                </p>
              )}

              <Button
                className="w-full justify-center"
                variant="accent"
                loading={checkout.isPending}
                disabled={!gateway || !totals}
                onClick={() => checkout.mutate()}
              >
                {t('Siparişi tamamla')}</Button>
              <Button
                variant="ghost"
                className="w-full justify-center"
                onClick={() => cart.clear()}
              >
                {t('Sepeti boşalt')}</Button>
            </CardBody>
          </Card>
        </div>
      </div>
    </>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between">
      <dt className="muted-text">{label}</dt>
      <dd className="tabular">{value}</dd>
    </div>
  )
}
