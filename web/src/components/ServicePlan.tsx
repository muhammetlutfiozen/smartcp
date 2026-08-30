import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowUpDown, PackagePlus, Trash2 } from 'lucide-react'
import { ApiError, api, fetchData } from '@/lib/api'
import { date, money } from '@/lib/format'
import { cycleLabel, status } from '@/lib/status'
import {
  Badge, Button, Card, CardBody, CardHeader, LoadingBlock, Modal, useToast,
} from '@/components/ui'

interface UpgradeQuote {
  service_id: number
  current_product: string
  new_product: string
  current_cycle: string
  new_cycle: string
  days_remaining: number
  days_in_term: number
  unused_credit: string
  new_term_charge: string
  setup_fee: string
  amount_due: string
  currency: string
  is_downgrade: boolean
  next_due_date: string
  new_product_id: number
}

interface AddonOffer {
  addon: { id: number; name: string; description: string }
  cycle: string
  setup: string
  recurring: string
  currency: string
  owned: boolean
}

interface OwnedAddon {
  id: number
  name: string
  status: string
  recurring_amount: string
  billing_cycle: string
  next_due_date: string | null
}

/** UpgradePanel offers the plan changes a service may move to and prices the
 *  chosen one before the customer commits. */
export function UpgradePanel({ serviceID, active }: { serviceID: string; active: boolean }) {
  const toast = useToast()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [chosen, setChosen] = useState<UpgradeQuote | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'service', serviceID, 'upgrades'],
    queryFn: () => fetchData<UpgradeQuote[]>(`/client/services/${serviceID}/upgrades`),
    enabled: active,
  })

  // The list is priced when the page loads; re-quoting on selection makes sure
  // the customer confirms the figure that will actually be billed.
  const quote = useQuery({
    queryKey: ['client', 'service', serviceID, 'upgrade-quote', chosen?.new_product_id, chosen?.new_cycle],
    queryFn: () =>
      api
        .post<UpgradeQuote>(`/client/services/${serviceID}/upgrade/quote`, {
          product_id: chosen?.new_product_id,
          billing_cycle: chosen?.new_cycle,
        })
        .then((envelope) => envelope.data),
    enabled: !!chosen,
  })

  const apply = useMutation({
    mutationFn: (option: UpgradeQuote) =>
      api.post<{ invoice: { id: number } }>(`/client/services/${serviceID}/upgrade`, {
        product_id: option.new_product_id,
        billing_cycle: option.new_cycle,
      }),
    onSuccess: ({ data: result }) => {
      toast.success('Paket değişikliği alındı', 'Ödeme sonrası uygulanacak.')
      queryClient.invalidateQueries({ queryKey: ['client', 'service', serviceID] })
      setChosen(null)
      if (result?.invoice?.id) navigate(`/panel/faturalar/${result.invoice.id}`)
    },
    onError: (error) =>
      toast.error('Değişiklik yapılamadı', error instanceof ApiError ? error.message : ''),
  })

  const options = data ?? []
  if (!active || isLoading || options.length === 0) return null

  return (
    <>
      <Card>
        <CardHeader
          title="Paket değiştir"
          description="Kalan sürenin kullanılmayan kısmı yeni pakete mahsup edilir."
        />
        <ul className="divide-y divide-[var(--border)]">
          {options.map((option) => (
            <li
              key={`${option.new_product_id}-${option.new_cycle}`}
              className="flex flex-wrap items-center gap-3 px-5 py-3"
            >
              <div className="min-w-0 flex-1">
                <p className="font-medium">{option.new_product}</p>
                <p className="muted-text text-sm">
                  {cycleLabel(option.new_cycle)} ·{' '}
                  {money(option.new_term_charge, option.currency)}
                  {option.is_downgrade && ' · düşürme'}
                </p>
              </div>
              <span className="tabular text-sm font-semibold">
                {money(option.amount_due, option.currency)}
              </span>
              <Button variant="secondary" size="sm" onClick={() => setChosen(option)}>
                <ArrowUpDown className="size-4" /> Seç
              </Button>
            </li>
          ))}
        </ul>
      </Card>

      <Modal
        open={!!chosen}
        onClose={() => setChosen(null)}
        title="Paket değişikliğini onaylayın"
        footer={
          chosen && (
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setChosen(null)}>
                Vazgeç
              </Button>
              <Button
                loading={apply.isPending}
                disabled={quote.isLoading}
                onClick={() => apply.mutate(chosen)}
              >
                Onayla ve faturalandır
              </Button>
            </div>
          )
        }
      >
        {chosen &&
          (quote.isLoading ? (
            <LoadingBlock rows={4} />
          ) : (
            (() => {
              const priced = quote.data ?? chosen
              return (
                <dl className="space-y-2 text-sm">
                  <Line label="Mevcut paket" value={priced.current_product} />
                  <Line label="Yeni paket" value={priced.new_product} />
                  <Line label="Yeni dönem" value={cycleLabel(priced.new_cycle)} />
                  <Line
                    label="Kalan süre"
                    value={`${priced.days_remaining} / ${priced.days_in_term} gün`}
                  />
                  <Line
                    label="Kullanılmayan süre alacağı"
                    value={`− ${money(priced.unused_credit, priced.currency)}`}
                  />
                  <Line
                    label="Yeni dönem ücreti"
                    value={money(priced.new_term_charge, priced.currency)}
                  />
                  {Number.parseFloat(priced.setup_fee) > 0 && (
                    <Line
                      label="Kurulum ücreti"
                      value={money(priced.setup_fee, priced.currency)}
                    />
                  )}
                  <div className="flex justify-between border-t border-[var(--border)] pt-2 font-semibold">
                    <dt>Ödenecek tutar</dt>
                    <dd className="tabular">{money(priced.amount_due, priced.currency)}</dd>
                  </div>
                  <p className="muted-text pt-1 text-xs">
                    Sonraki ödeme tarihi: {date(priced.next_due_date)}
                  </p>
                </dl>
              )
            })()
          ))}
      </Modal>
    </>
  )
}

/** AddonPanel lists the extras attached to a service and what may be added. */
export function AddonPanel({ serviceID, active }: { serviceID: string; active: boolean }) {
  const toast = useToast()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [confirmCancel, setConfirmCancel] = useState<OwnedAddon | null>(null)

  const { data } = useQuery({
    queryKey: ['client', 'service', serviceID, 'addons'],
    queryFn: () =>
      fetchData<{ owned: OwnedAddon[] | null; available: AddonOffer[] | null }>(
        `/client/services/${serviceID}/addons`,
      ),
  })

  const purchase = useMutation({
    mutationFn: (addonID: number) =>
      api.post<{ invoice: { id: number } }>(`/client/services/${serviceID}/addons`, {
        addon_id: addonID,
        payment_method: 'banktransfer',
      }),
    onSuccess: ({ data: result }) => {
      toast.success('Ek hizmet siparişi alındı', 'Ödeme sonrası etkinleşecek.')
      queryClient.invalidateQueries({ queryKey: ['client', 'service', serviceID, 'addons'] })
      if (result?.invoice?.id) navigate(`/panel/faturalar/${result.invoice.id}`)
    },
    onError: (error) =>
      toast.error('Sipariş oluşturulamadı', error instanceof ApiError ? error.message : ''),
  })

  const cancel = useMutation({
    mutationFn: (addonID: number) => api.delete(`/client/addons/${addonID}`),
    onSuccess: () => {
      toast.success('Ek hizmet iptal edildi')
      queryClient.invalidateQueries({ queryKey: ['client', 'service', serviceID, 'addons'] })
      setConfirmCancel(null)
    },
    onError: (error) =>
      toast.error('İptal edilemedi', error instanceof ApiError ? error.message : ''),
  })

  const owned = data?.owned ?? []
  const available = (data?.available ?? []).filter((offer) => !offer.owned)
  if (owned.length === 0 && available.length === 0) return null

  return (
    <>
      <Card>
        <CardHeader title="Ek hizmetler" description="Bu hizmete bağlı ekstralar." />

        {owned.length > 0 && (
          <ul className="divide-y divide-[var(--border)]">
            {owned.map((addon) => {
              const info = status('service', addon.status)
              return (
                <li key={addon.id} className="flex flex-wrap items-center gap-3 px-5 py-3">
                  <div className="min-w-0 flex-1">
                    <p className="font-medium">{addon.name}</p>
                    <p className="muted-text text-sm">
                      {money(addon.recurring_amount)} / {cycleLabel(addon.billing_cycle)}
                      {addon.next_due_date && ` · Sonraki: ${date(addon.next_due_date)}`}
                    </p>
                  </div>
                  <Badge tone={info.tone}>{info.label}</Badge>
                  {addon.status === 'active' && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setConfirmCancel(addon)}
                      aria-label={`${addon.name} ek hizmetini iptal et`}
                    >
                      <Trash2 className="size-4" />
                    </Button>
                  )}
                </li>
              )
            })}
          </ul>
        )}

        {active && available.length > 0 && (
          <CardBody className="space-y-2 border-t border-[var(--border)]">
            <p className="data-label">Eklenebilir</p>
            {available.map((offer) => (
              <div
                key={offer.addon.id}
                className="flex flex-wrap items-center gap-3 rounded-lg border border-[var(--border)] p-3"
              >
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{offer.addon.name}</p>
                  {offer.addon.description && (
                    <p className="muted-text text-sm">{offer.addon.description}</p>
                  )}
                </div>
                <span className="tabular text-sm">
                  {money(offer.recurring, offer.currency)} / {cycleLabel(offer.cycle)}
                </span>
                <Button
                  variant="secondary"
                  size="sm"
                  loading={purchase.isPending}
                  onClick={() => purchase.mutate(offer.addon.id)}
                >
                  <PackagePlus className="size-4" /> Ekle
                </Button>
              </div>
            ))}
          </CardBody>
        )}
      </Card>

      <Modal
        open={!!confirmCancel}
        onClose={() => setConfirmCancel(null)}
        title="Ek hizmeti iptal et"
        description={
          confirmCancel
            ? `${confirmCancel.name} hemen sonlandırılacak. Bu işlem geri alınamaz.`
            : undefined
        }
        footer={
          confirmCancel && (
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setConfirmCancel(null)}>
                Vazgeç
              </Button>
              <Button
                variant="danger"
                loading={cancel.isPending}
                onClick={() => cancel.mutate(confirmCancel.id)}
              >
                İptal et
              </Button>
            </div>
          )
        }
      >
        <p className="text-sm">
          İptal sonrası bu ek hizmet için yeni fatura düzenlenmez.
        </p>
      </Modal>
    </>
  )
}

function Line({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between gap-4">
      <dt className="muted-text">{label}</dt>
      <dd className="tabular text-right">{value}</dd>
    </div>
  )
}
