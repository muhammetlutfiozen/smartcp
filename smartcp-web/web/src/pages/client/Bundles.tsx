import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Package, Sparkles } from 'lucide-react'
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
  Modal,
  Select,
  useToast,
} from '@/components/ui'
import { ApiError, api, fetchData } from '@/lib/api'
import { money } from '@/lib/format'
import { cycleLabel } from '@/lib/status'
import { t } from '@/i18n'

interface BundleOfferItem {
  product_name: string
  cycle: string
  list_price: string
  bundle_price: string
}

interface BundleOffer {
  bundle: { id: number; name: string; description: string }
  items: BundleOfferItem[]
  total: string
  saving: string
  currency: string
  available: boolean
  reason?: string
}

interface Gateway {
  module: string
  display_name: string
}

export default function ClientBundles() {
  const toast = useToast()
  const navigate = useNavigate()
  const [ordering, setOrdering] = useState<BundleOffer | null>(null)
  const [domain, setDomain] = useState('')
  const [gateway, setGateway] = useState('')

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'bundles'],
    queryFn: () => fetchData<BundleOffer[]>('/client/bundles'),
  })

  const { data: gateways } = useQuery({
    queryKey: ['store', 'gateways'],
    queryFn: () => fetchData<Gateway[]>('/store/gateways'),
  })

  const order = useMutation({
    mutationFn: () =>
      api.post<{ order: { id: number }; invoice: { id: number } }>('/client/bundles/order', {
        bundle_id: ordering?.bundle.id,
        domain: domain.trim(),
        payment_method: gateway || gateways?.[0]?.module || 'banktransfer',
      }),
    onSuccess: ({ data: result }) => {
      toast.success(t('Siparişiniz alındı'), t('Ödeme adımına yönlendiriliyorsunuz.'))
      setOrdering(null)
      navigate(`/panel/invoices/${result.invoice.id}`)
    },
    onError: (error) =>
      toast.error(t('Sipariş oluşturulamadı'), error instanceof ApiError ? error.message : ''),
  })

  const offers = data ?? []

  return (
    <>
      <PageHeader
        title={t('Paket Teklifleri')}
        description={t('Birlikte alındığında indirimli fiyatlanan hizmet setleri.')}
      />

      {isLoading ? (
        <LoadingBlock />
      ) : offers.length === 0 ? (
        <Card className="p-6">
          <EmptyState
            icon={<Package className="size-6" />}
            title={t('Şu anda teklif yok')}
            description={t('Kampanyalı paket setleri burada listelenir.')}
          />
        </Card>
      ) : (
        <div className="grid gap-5 md:grid-cols-2">
          {offers.map((offer) => (
            <Card key={offer.bundle.id} className="flex flex-col">
              <CardHeader
                title={offer.bundle.name}
                description={offer.bundle.description}
                action={
                  Number.parseFloat(offer.saving) > 0 && (
                    <Badge tone="success">
                      <Sparkles className="mr-1 inline size-3" />
                      {money(offer.saving, offer.currency)} {t('tasarruf')}</Badge>
                  )
                }
              />
              <CardBody className="flex-1 space-y-3">
                <ul className="divide-y divide-[var(--border)]">
                  {(offer.items ?? []).map((item, index) => (
                    <li key={index} className="flex items-center justify-between gap-3 py-2">
                      <div className="min-w-0">
                        <p className="text-sm font-medium">{item.product_name}</p>
                        <p className="muted-text text-xs">{cycleLabel(item.cycle)}</p>
                      </div>
                      <div className="text-right">
                        <p className="tabular text-sm font-medium">
                          {money(item.bundle_price, offer.currency)}
                        </p>
                        {item.list_price !== item.bundle_price && (
                          <p className="muted-text tabular text-xs line-through">
                            {money(item.list_price, offer.currency)}
                          </p>
                        )}
                      </div>
                    </li>
                  ))}
                </ul>

                <div className="flex items-center justify-between border-t border-[var(--border)] pt-3">
                  <span className="font-semibold">{t('Toplam')}</span>
                  <span className="tabular text-lg font-semibold">
                    {money(offer.total, offer.currency)}
                  </span>
                </div>

                {offer.available ? (
                  <Button
                    className="w-full justify-center"
                    onClick={() => {
                      setOrdering(offer)
                      setGateway(gateways?.[0]?.module ?? '')
                    }}
                  >
                    {t('Bu paketi al')}</Button>
                ) : (
                  <p className="muted-text text-sm">{offer.reason || t('Şu anda satışa kapalı.')}</p>
                )}
              </CardBody>
            </Card>
          ))}
        </div>
      )}

      <Modal
        open={!!ordering}
        onClose={() => setOrdering(null)}
        title={ordering ? t('{0} siparişi', { 0: ordering.bundle.name }) : ''}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setOrdering(null)}>
              {t('Vazgeç')}</Button>
            <Button loading={order.isPending} onClick={() => order.mutate()}>
              {t('Siparişi tamamla')}</Button>
          </div>
        }
      >
        {ordering && (
          <div className="space-y-4">
            <Field
              label={t('Alan adı')}
              htmlFor="bundle-domain"
              hint={t('Paketteki hizmetlere bağlanacak alan adı.')}
            >
              <Input
                id="bundle-domain"
                value={domain}
                placeholder="ornek.com"
                onChange={(event) => setDomain(event.target.value)}
              />
            </Field>
            <Field label={t('Ödeme yöntemi')} htmlFor="bundle-gateway" required>
              <Select
                id="bundle-gateway"
                value={gateway}
                onChange={(event) => setGateway(event.target.value)}
              >
                {(gateways ?? []).map((item) => (
                  <option key={item.module} value={item.module}>
                    {item.display_name}
                  </option>
                ))}
              </Select>
            </Field>
            <p className="muted-text text-sm">
              {t('Toplam')}{' '}{money(ordering.total, ordering.currency)} {t('tutarında fatura düzenlenecek.')}</p>
          </div>
        )}
      </Modal>
    </>
  )
}
