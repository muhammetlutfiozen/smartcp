import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { CheckCircle2, Clock, Loader2 } from 'lucide-react'
import { fetchData } from '@/lib/api'
import { money } from '@/lib/format'
import { t } from '@/i18n'
import { Button, Card, CardBody } from '@/components/ui'

interface Invoice {
  id: number
  number: string
  status: string
  total: string
  currency: string
}

const POLL_MS = 2500
const POLL_LIMIT = 12

/** PaymentReturn is where a gateway sends the customer back after checkout.
 *  The payment itself is confirmed by the gateway's webhook, which can arrive
 *  a few seconds after the redirect, so the page polls the invoice briefly
 *  rather than declaring a verdict from the return URL alone. */
export default function PaymentReturn() {
  const [params] = useSearchParams()
  const invoiceId = params.get('invoice')
  const [polls, setPolls] = useState(0)

  const { data: invoice } = useQuery({
    queryKey: ['client', 'invoice', invoiceId, 'return'],
    queryFn: () => fetchData<Invoice>(`/client/invoices/${invoiceId}`),
    enabled: !!invoiceId,
    refetchInterval: (query) => {
      const current = query.state.data
      if (current?.status === 'paid' || polls >= POLL_LIMIT) return false
      return POLL_MS
    },
  })

  useEffect(() => {
    if (!invoice || invoice.status === 'paid') return
    const timer = setTimeout(() => setPolls((count) => count + 1), POLL_MS)
    return () => clearTimeout(timer)
  }, [invoice, polls])

  const paid = invoice?.status === 'paid'
  const waiting = !paid && polls < POLL_LIMIT

  return (
    <div className="mx-auto max-w-lg py-10">
      <Card>
        <CardBody className="space-y-4 text-center">
          {paid ? (
            <CheckCircle2 className="mx-auto size-12 text-[var(--success)]" />
          ) : waiting ? (
            <Loader2 className="mx-auto size-12 animate-spin text-[var(--primary)]" />
          ) : (
            <Clock className="mx-auto size-12 text-[var(--warning)]" />
          )}

          <h1 className="text-xl font-semibold">
            {paid
              ? t('Ödemeniz alındı')
              : waiting
                ? t('Ödemeniz doğrulanıyor…')
                : t('Ödeme onayı henüz ulaşmadı')}
          </h1>

          <p className="muted-text text-sm">
            {paid
              ? t('Teşekkürler. Faturanız ödendi olarak işaretlendi; hizmetleriniz kısa süre içinde etkinleşir.')
              : waiting
                ? t('Ödeme sağlayıcısından onay bekleniyor, bu birkaç saniye sürebilir.')
                : t('Ödeme sağlayıcısı henüz onay göndermedi. Kartınızdan çekim yapıldıysa endişelenmeyin; onay ulaştığında fatura otomatik olarak güncellenir.')}
          </p>

          {invoice && (
            <p className="text-sm">
              {t('Fatura')} <span className="font-mono">{invoice.number}</span> ·{' '}
              {money(invoice.total, invoice.currency)}
            </p>
          )}

          <div className="flex justify-center gap-2 pt-2">
            {invoiceId && (
              <Link to={`/panel/invoices/${invoiceId}`}>
                <Button variant={paid ? 'primary' : 'outline'}>{t('Faturayı görüntüle')}</Button>
              </Link>
            )}
            <Link to="/panel">
              <Button variant="outline">{t('Panele dön')}</Button>
            </Link>
          </div>
        </CardBody>
      </Card>
    </div>
  )
}
