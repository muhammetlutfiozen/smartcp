import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Ban, Check, Receipt, ShieldAlert } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  Checkbox,
  Field,
  LoadingBlock,
  Modal,
  Textarea,
  useToast,
} from '@/components/ui'
import { ApiError, api, fetchData } from '@/lib/api'
import { useAuth } from '@/hooks/useAuth'
import { date, dateTime, money } from '@/lib/format'
import { cycleLabel, status } from '@/lib/status'
import { t } from '@/i18n'

interface OrderItem {
  id: number
  type: string
  product_id: number
  service_id: number
  domain_id: number
  domain: string
  description: string
  billing_cycle: string
  quantity: number
  years: number
  setup_fee: string
  recurring_amount: string
  amount: string
  status: string
}

interface Order {
  id: number
  client_id: number
  number: string
  invoice_id: number
  status: string
  date: string
  payment_method: string
  amount: string
  currency: string
  promo_code: string
  discount: string
  ip_address: string
  notes: string
  admin_notes: string
  fraud_module: string
  fraud_score: number
  client?: { first_name: string; last_name: string; company_name: string; email: string }
  items: OrderItem[] | null
}

const ITEM_TYPES: Record<string, string> = {
  product: t('Ürün'),
  addon: 'Ek hizmet',
  domain_register: t('Alan adı kaydı'),
  domain_transfer: t('Alan adı transferi'),
  domain_renew: t('Alan adı yenileme'),
}

export default function AdminOrderDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const [confirm, setConfirm] = useState<'accept' | 'cancel' | 'fraud' | null>(null)
  const [reason, setReason] = useState('')
  const [provision, setProvision] = useState(true)

  const { data: order, isLoading } = useQuery({
    queryKey: ['admin', 'order', id],
    queryFn: () => fetchData<Order>(`/admin/orders/${id}`),
    enabled: !!id,
  })

  const act = useMutation({
    mutationFn: (action: string) =>
      api.post(`/admin/orders/${id}/action`, { action, reason, provision }),
    onSuccess: () => {
      toast.success(t('Sipariş güncellendi'))
      void queryClient.invalidateQueries({ queryKey: ['admin', 'order', id] })
      void queryClient.invalidateQueries({ queryKey: ['admin-orders'] })
      setConfirm(null)
      setReason('')
    },
    onError: (error) =>
      toast.error(t('İşlem başarısız'), error instanceof ApiError ? error.message : ''),
  })

  if (isLoading || !order) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const info = status('order', order.status)
  const clientName =
    order.client?.company_name ||
    `${order.client?.first_name ?? ''} ${order.client?.last_name ?? ''}`.trim()
  const pending = order.status === 'pending' || order.status === 'fraud'

  return (
    <>
      <PageHeader
        title={t('Sipariş {0}', { 0: order.number })}
        description={
          <Link to={`/admin/clients/${order.client_id}`} className="hover:underline">
            {clientName || order.client?.email}
          </Link>
        }
        breadcrumb={
          <Link to="/admin/orders" className="hover:underline">
            {t('← Siparişler')}</Link>
        }
        actions={<Badge tone={info.tone}>{info.label}</Badge>}
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader
            title={t('Sipariş kalemleri')}
            description={`${dateTime(order.date)} · ${order.payment_method}`}
          />
          <div className="overflow-x-auto">
            <table className="w-full min-w-max text-sm">
              <thead>
                <tr className="border-b border-[var(--border)]">
                  <th className="data-label px-5 py-2.5 text-left">{t('Açıklama')}</th>
                  <th className="data-label px-5 py-2.5 text-left">{t('Tür')}</th>
                  <th className="data-label px-5 py-2.5 text-left">{t('Dönem')}</th>
                  <th className="data-label px-5 py-2.5 text-right">{t('Tutar')}</th>
                </tr>
              </thead>
              <tbody>
                {(order.items ?? []).map((item) => (
                  <tr key={item.id} className="border-b border-[var(--border)] last:border-0">
                    <td className="px-5 py-3">
                      <p>{item.description}</p>
                      {item.service_id > 0 && (
                        <Link
                          to={`/admin/services/${item.service_id}`}
                          className="text-xs text-[var(--primary)] hover:underline"
                        >
                          {t('Hizmet #')}{item.service_id}
                        </Link>
                      )}
                      {item.domain_id > 0 && (
                        <Link
                          to={`/admin/domains/${item.domain_id}`}
                          className="text-xs text-[var(--primary)] hover:underline"
                        >
                          {t('Alan adı #')}{item.domain_id}
                        </Link>
                      )}
                    </td>
                    <td className="muted-text px-5 py-3 text-xs">
                      {ITEM_TYPES[item.type] ?? item.type}
                    </td>
                    <td className="muted-text px-5 py-3 text-xs">
                      {item.billing_cycle ? cycleLabel(item.billing_cycle) : t('{0} yıl', { 0: item.years })}
                    </td>
                    <td className="tabular px-5 py-3 text-right">
                      {money(item.amount, order.currency)}
                      {Number.parseFloat(item.setup_fee) > 0 && (
                        <span className="muted-text block text-xs">
                          + {money(item.setup_fee, order.currency)} {t('kurulum')}</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <CardBody className="border-t border-[var(--border)]">
            <dl className="ml-auto w-full max-w-xs space-y-1 text-sm">
              {Number.parseFloat(order.discount) > 0 && (
                <div className="flex justify-between">
                  <dt className="muted-text">
                    {t('İndirim')}{order.promo_code && ` (${order.promo_code})`}
                  </dt>
                  <dd className="tabular">− {money(order.discount, order.currency)}</dd>
                </div>
              )}
              <div className="flex justify-between border-t border-[var(--border)] pt-1 font-semibold">
                <dt>{t('Sipariş tutarı')}</dt>
                <dd className="tabular">{money(order.amount, order.currency)}</dd>
              </div>
            </dl>
          </CardBody>
        </Card>

        <div className="space-y-6">
          <Card>
            <CardHeader title={t('İşlemler')} />
            <CardBody className="space-y-2">
              {order.invoice_id > 0 && (
                <Link
                  to={`/admin/invoices/${order.invoice_id}`}
                  className="flex w-full items-center gap-2 rounded-lg border border-[var(--border)] px-4 py-2.5 text-sm hover:bg-[var(--muted)]"
                >
                  <Receipt className="size-4" />
                  {t('Faturayı görüntüle')}</Link>
              )}

              {can('orders.manage') && pending && (
                <>
                  <Button
                    className="w-full justify-start"
                    onClick={() => setConfirm('accept')}
                  >
                    <Check className="size-4" /> {t('Siparişi onayla')}</Button>
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    onClick={() => setConfirm('cancel')}
                  >
                    <Ban className="size-4" /> {t('İptal et')}</Button>
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    onClick={() => setConfirm('fraud')}
                  >
                    <ShieldAlert className="size-4" /> {t('Dolandırıcılık işaretle')}</Button>
                </>
              )}
              {!pending && (
                <p className="muted-text text-sm">
                  {t('Bu sipariş')}{' '}{info.label.toLocaleLowerCase('tr')} {t('durumunda; işlem yapılamaz.')}</p>
              )}
            </CardBody>
          </Card>

          <Card>
            <CardHeader title={t('Sipariş bilgileri')} />
            <CardBody>
              <dl className="space-y-2 text-sm">
                <Row label={t('Tarih')} value={date(order.date)} />
                <Row label={t('Ödeme yöntemi')} value={order.payment_method || '—'} />
                <Row label={t('IP adresi')} value={order.ip_address || '—'} />
                {order.fraud_module && (
                  <Row
                    label={t('Risk puanı')}
                    value={`${order.fraud_score} (${order.fraud_module})`}
                  />
                )}
              </dl>
              {order.notes && (
                <div className="mt-3 rounded-lg bg-[var(--surface-2)] p-3">
                  <p className="data-label mb-1">{t('Müşteri notu')}</p>
                  <p className="whitespace-pre-line text-sm">{order.notes}</p>
                </div>
              )}
              {order.admin_notes && (
                <div className="mt-3 rounded-lg bg-[var(--surface-2)] p-3">
                  <p className="data-label mb-1">{t('Dahili not')}</p>
                  <p className="whitespace-pre-line text-sm">{order.admin_notes}</p>
                </div>
              )}
            </CardBody>
          </Card>
        </div>
      </div>

      <Modal
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title={
          confirm === 'accept'
            ? t('Siparişi onayla')
            : confirm === 'cancel'
              ? t('Siparişi iptal et')
              : t('Dolandırıcılık olarak işaretle')
        }
        description={
          confirm === 'accept'
            ? t('Hizmetler oluşturulur; sağlama seçiliyse sunucuya kurulum komutu gönderilir.')
            : undefined
        }
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setConfirm(null)}>
              {t('Vazgeç')}</Button>
            <Button
              variant={confirm === 'accept' ? 'primary' : 'danger'}
              loading={act.isPending}
              onClick={() => confirm && act.mutate(confirm)}
            >
              {confirm === 'accept' ? t('Onayla') : confirm === 'cancel' ? t('İptal et') : t('İşaretle')}
            </Button>
          </div>
        }
      >
        {confirm === 'accept' ? (
          <Checkbox
            label={t('Sunucu modülüyle otomatik kurulum yap')}
            description={t('Kapalıysa hizmetler beklemede kalır ve elle kurulur.')}
            checked={provision}
            onChange={(event) => setProvision(event.target.checked)}
          />
        ) : (
          <Field label={t('Gerekçe')} htmlFor="order-reason">
            <Textarea
              id="order-reason"
              rows={3}
              value={reason}
              onChange={(event) => setReason(event.target.value)}
            />
          </Field>
        )}
      </Modal>
    </>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between gap-4">
      <dt className="muted-text">{label}</dt>
      <dd className="text-right">{value}</dd>
    </div>
  )
}
