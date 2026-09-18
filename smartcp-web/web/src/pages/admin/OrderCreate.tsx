import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Plus, Trash2, ShoppingCart } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { t } from '@/i18n'
import { PageHeader } from '@/layouts/Shell'
import { ClientPicker } from '@/components/ClientPicker'
import { Button, Card, CardBody, CardHeader, Field, Input, Select, Textarea, useToast } from '@/components/ui'

interface Product { id: number; name: string; group_id: number; type: string }
interface Gateway { module: string; display_name: string }

interface Line {
  product_id: number
  billing_cycle: string
  domain: string
  quantity: number
}

const CYCLES = ['monthly', 'quarterly', 'semiannually', 'annually', 'biennially', 'triennially', 'onetime']
const CYCLE_LABELS: Record<string, string> = {
  monthly: t('Aylık'), quarterly: t('3 Aylık'), semiannually: t('6 Aylık'), annually: t('Yıllık'),
  biennially: t('2 Yıllık'), triennially: t('3 Yıllık'), onetime: 'Tek seferlik',
}

/** OrderCreate places an order on a customer's behalf, through the same
 *  pricing and invoicing path the store uses. */
export default function AdminOrderCreate() {
  const toast = useToast()
  const navigate = useNavigate()
  const [clientId, setClientId] = useState(0)
  const [lines, setLines] = useState<Line[]>([{ product_id: 0, billing_cycle: 'monthly', domain: '', quantity: 1 }])
  const [paymentMethod, setPaymentMethod] = useState('')
  const [promo, setPromo] = useState('')
  const [notes, setNotes] = useState('')

  const { data: products } = useQuery({
    queryKey: ['admin', 'products', 'picker'],
    queryFn: () => fetchData<Product[]>('/admin/products', { per_page: 200 }),
  })
  const { data: gateways } = useQuery({
    queryKey: ['admin', 'gateways', 'picker'],
    queryFn: () => fetchData<Gateway[]>('/store/gateways'),
  })

  const place = useMutation({
    mutationFn: () =>
      api.post<{ order: { id: number; number: string } }>('/admin/orders', {
        client_id: clientId,
        items: lines.filter((line) => line.product_id > 0).map((line) => ({
          type: 'product', product_id: line.product_id, billing_cycle: line.billing_cycle,
          domain: line.domain, quantity: line.quantity,
        })),
        payment_method: paymentMethod,
        promo_code: promo,
        notes,
      }),
    onSuccess: (result) => {
      toast.success(t('Sipariş oluşturuldu'), result.data.order.number)
      navigate(`/admin/orders/${result.data.order.id}`)
    },
    onError: (error) => toast.error(t('Sipariş oluşturulamadı'), error instanceof ApiError ? error.message : ''),
  })

  const update = (index: number, patch: Partial<Line>) =>
    setLines((current) => current.map((line, i) => (i === index ? { ...line, ...patch } : line)))
  const ready = clientId > 0 && paymentMethod !== '' && lines.some((line) => line.product_id > 0)

  return (
    <>
      <PageHeader title={t('Yeni Sipariş Ekle')} description={t('Müşteri adına sipariş oluşturun; fatura ve kurulum mağazadaki akışla aynı şekilde ilerler.')} />
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Card>
            <CardHeader title={t('Müşteri')} />
            <CardBody>
              <ClientPicker value={clientId} onChange={setClientId} />
            </CardBody>
          </Card>
          <Card>
            <CardHeader title={t('Kalemler')} />
            <CardBody className="space-y-3">
              {lines.map((line, index) => (
                <div key={index} className="grid gap-2 rounded-lg border border-[var(--border)] p-3 sm:grid-cols-[2fr_1fr_1.5fr_auto]">
                  <Select value={line.product_id} onChange={(event) => update(index, { product_id: Number(event.target.value) })}>
                    <option value={0}>{t('Ürün seçin')}</option>
                    {(products ?? []).map((product) => <option key={product.id} value={product.id}>{product.name}</option>)}
                  </Select>
                  <Select value={line.billing_cycle} onChange={(event) => update(index, { billing_cycle: event.target.value })}>
                    {CYCLES.map((cycle) => <option key={cycle} value={cycle}>{t(CYCLE_LABELS[cycle])}</option>)}
                  </Select>
                  <Input placeholder={t('Alan adı (isteğe bağlı)')} value={line.domain} onChange={(event) => update(index, { domain: event.target.value })} />
                  <Button variant="ghost" size="sm" aria-label={t('Kalemi kaldır')} disabled={lines.length === 1} onClick={() => setLines((current) => current.filter((_, i) => i !== index))}>
                    <Trash2 className="size-4" />
                  </Button>
                </div>
              ))}
              <Button variant="outline" onClick={() => setLines((current) => [...current, { product_id: 0, billing_cycle: 'monthly', domain: '', quantity: 1 }])}>
                <Plus className="size-4" /> {t('Kalem ekle')}
              </Button>
            </CardBody>
          </Card>
        </div>
        <div className="space-y-6">
          <Card>
            <CardHeader title={t('Ödeme')} />
            <CardBody className="space-y-3">
              <Field label={t('Ödeme yöntemi')} required>
                <Select value={paymentMethod} onChange={(event) => setPaymentMethod(event.target.value)}>
                  <option value="">{t('Seçin')}</option>
                  {(gateways ?? []).map((gateway) => <option key={gateway.module} value={gateway.module}>{gateway.display_name}</option>)}
                </Select>
              </Field>
              <Field label={t('Promosyon kodu')}>
                <Input value={promo} onChange={(event) => setPromo(event.target.value)} />
              </Field>
              <Field label={t('Not')}>
                <Textarea rows={3} value={notes} onChange={(event) => setNotes(event.target.value)} />
              </Field>
              <Button className="w-full justify-center" disabled={!ready} loading={place.isPending} onClick={() => place.mutate()}>
                <ShoppingCart className="size-4" /> {t('Siparişi oluştur')}
              </Button>
              <p className="muted-text text-xs">{t('Fatura oluşturulur ve müşteriye e-postayla gönderilir. Havale gibi çevrimdışı yöntemlerde sipariş ödeme onayına kadar bekler.')}</p>
            </CardBody>
          </Card>
        </div>
      </div>
    </>
  )
}
