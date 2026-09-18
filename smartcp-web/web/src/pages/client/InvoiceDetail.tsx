import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Download, Printer, Wallet, CreditCard } from 'lucide-react'
import { api, download, fetchData, ApiError } from '@/lib/api'
import { date, money } from '@/lib/format'
import { status } from '@/lib/status'
import { useAuth } from '@/hooks/useAuth'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge, Button, Card, CardBody, CardHeader, LoadingBlock, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

interface InvoiceResponse {
  invoice: {
    id: number
    number: string
    status: string
    invoice_date: string
    due_date: string
    date_paid: string | null
    subtotal: string
    tax: string
    tax2: string
    tax_rate: string
    credit: string
    total: string
    amount_paid: string
    currency: string
    notes: string
    items: { id: number; description: string; quantity: number; amount: string }[]
    transactions: { id: number; gateway: string; date: string; amount_in: string; transaction_id: string }[]
  }
  gateways: { module: string; display_name: string; type: string; instructions: string }[]
}

export default function ClientInvoiceDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { client } = useAuth()
  const [gateway, setGateway] = useState('')

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'invoice', id],
    queryFn: () => fetchData<InvoiceResponse>(`/client/invoices/${id}`),
    enabled: !!id,
  })

  async function savePDF() {
    try {
      await download(`/client/invoices/${id}/pdf`)
    } catch (error) {
      toast.error(t('PDF alınamadı'), error instanceof ApiError ? error.message : '')
    }
  }

  const pay = useMutation({
    mutationFn: (module: string) =>
      api.post<{ method: string; url?: string; html?: string }>(`/client/invoices/${id}/pay`, {
        gateway: module,
      }),
    onSuccess: ({ data: form }) => {
      if (form.url) {
        window.location.href = form.url
        return
      }
      if (form.html) {
        // A gateway that returns an embeddable form is rendered in a new tab.
        const tab = window.open('', '_blank')
        tab?.document.write(form.html)
        tab?.document.close()
        return
      }
      toast.success(t('Ödeme talimatları hazır'), t('Aşağıdaki bilgilerle ödeme yapabilirsiniz.'))
    },
    onError: (error) => toast.error(t('Ödeme başlatılamadı'), describe(error)),
  })

  const payWithCredit = useMutation({
    mutationFn: () => api.post(`/client/invoices/${id}/pay-credit`),
    onSuccess: () => {
      toast.success(t('Bakiyenizden ödendi'))
      void queryClient.invalidateQueries({ queryKey: ['client', 'invoice', id] })
    },
    onError: (error) => toast.error(t('Ödeme yapılamadı'), describe(error)),
  })

  if (isLoading || !data) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const { invoice, gateways } = data
  const info = status('invoice', invoice.status)
  const balance = Number(invoice.total) - Number(invoice.amount_paid)
  const payable = invoice.status === 'unpaid' && balance > 0
  const credit = Number(client?.credit ?? 0)
  const selected = gateways.find((item) => item.module === gateway)

  return (
    <>
      <PageHeader
        title={`Fatura ${invoice.number}`}
        breadcrumb={
          <Link to="/panel/invoices" className="hover:underline">
            {t('← Faturalarım')}</Link>
        }
        actions={
          <>
            <Badge tone={info.tone}>{info.label}</Badge>
            <Button variant="outline" onClick={savePDF}>
              <Download className="size-4" />
              {t('PDF indir')}</Button>
            <Button variant="outline" onClick={() => window.print()}>
              <Printer className="size-4" />
              {t('Yazdır')}</Button>
          </>
        }
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader
            title={t('Fatura detayı')}
            description={t('Düzenlenme {0} · Son ödeme {1}', { 0: date(invoice.invoice_date), 1: date(invoice.due_date) })}
          />
          <div className="overflow-x-auto">
            <table className="w-full min-w-max text-sm">
              <thead>
                <tr className="border-b border-[var(--border)]">
                  <th className="data-label px-5 py-2.5 text-left">{t('Açıklama')}</th>
                  <th className="data-label px-5 py-2.5 text-right">{t('Adet')}</th>
                  <th className="data-label px-5 py-2.5 text-right">{t('Tutar')}</th>
                </tr>
              </thead>
              <tbody>
                {(invoice.items ?? []).map((item) => (
                  <tr key={item.id} className="border-b border-[var(--border)] last:border-0">
                    <td className="px-5 py-3">{item.description}</td>
                    <td className="tabular px-5 py-3 text-right">{item.quantity}</td>
                    <td className="tabular px-5 py-3 text-right">
                      {money(item.amount, invoice.currency)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <div className="space-y-2 border-t border-[var(--border)] px-5 py-4">
            <Row label={t('Ara toplam')} value={money(invoice.subtotal, invoice.currency)} />
            {Number(invoice.tax) > 0 && (
              <Row
                label={t('KDV (%{0})', { 0: Number(invoice.tax_rate).toFixed(0) })}
                value={money(invoice.tax, invoice.currency)}
              />
            )}
            {Number(invoice.credit) > 0 && (
              <Row
                label={t('Kullanılan bakiye')}
                value={`− ${money(invoice.credit, invoice.currency)}`}
              />
            )}
            <div className="flex items-center justify-between border-t border-[var(--border)] pt-2 text-base font-semibold">
              <span>{t('Genel toplam')}</span>
              <span className="tabular">{money(invoice.total, invoice.currency)}</span>
            </div>
            {Number(invoice.amount_paid) > 0 && invoice.status !== 'paid' && (
              <Row label={t('Kalan')} value={money(balance, invoice.currency)} />
            )}
          </div>

          {(invoice.transactions ?? []).length > 0 && (
            <div className="border-t border-[var(--border)] px-5 py-4">
              <h3 className="data-label mb-2">{t('Ödemeler')}</h3>
              <ul className="space-y-1.5">
                {(invoice.transactions ?? []).map((transaction) => (
                  <li key={transaction.id} className="flex justify-between gap-3 text-sm">
                    <span className="muted-text">
                      {date(transaction.date)} · {transaction.gateway}
                    </span>
                    <span className="tabular">{money(transaction.amount_in, invoice.currency)}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </Card>

        <div className="space-y-6">
          {payable && (
            <Card>
              <CardHeader title={t('Ödeme yap')} description={money(balance, invoice.currency)} />
              <CardBody className="space-y-3">
                {credit > 0 && (
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    loading={payWithCredit.isPending}
                    onClick={() => payWithCredit.mutate()}
                  >
                    <Wallet className="size-4" />
                    {t('Bakiyeden öde (')}{money(credit, invoice.currency)})
                  </Button>
                )}

                <fieldset className="space-y-2">
                  <legend className="data-label mb-1">{t('Ödeme yöntemi')}</legend>
                  {gateways.map((item) => (
                    <label
                      key={item.module}
                      className="flex cursor-pointer items-center gap-3 rounded-lg border border-[var(--border)] p-3 transition-colors hover:bg-[var(--muted)]/50 has-checked:border-[var(--primary)]"
                    >
                      <input
                        type="radio"
                        name="gateway"
                        value={item.module}
                        checked={gateway === item.module}
                        onChange={() => setGateway(item.module)}
                        className="size-4 accent-[var(--primary)]"
                      />
                      <span className="text-sm font-medium">{item.display_name}</span>
                    </label>
                  ))}
                </fieldset>

                {selected?.instructions && selected.type === 'offline' && (
                  <div className="rounded-lg bg-[var(--muted)] p-3 text-sm whitespace-pre-line">
                    {selected.instructions}
                  </div>
                )}

                <Button
                  className="w-full justify-center"
                  disabled={!gateway}
                  loading={pay.isPending}
                  onClick={() => pay.mutate(gateway)}
                >
                  <CreditCard className="size-4" />
                  {t('Ödemeye geç')}</Button>
              </CardBody>
            </Card>
          )}

          {invoice.status === 'paid' && (
            <Card>
              <CardBody>
                <p className="text-sm">
                  {t('Bu fatura')}{' '}<strong>{date(invoice.date_paid)}</strong> {t('tarihinde ödenmiştir.')}</p>
              </CardBody>
            </Card>
          )}

          {invoice.notes && (
            <Card>
              <CardHeader title={t('Notlar')} />
              <CardBody>
                <p className="text-sm whitespace-pre-line">{invoice.notes}</p>
              </CardBody>
            </Card>
          )}
        </div>
      </div>
    </>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between text-sm">
      <span className="muted-text">{label}</span>
      <span className="tabular">{value}</span>
    </div>
  )
}

function describe(error: unknown): string {
  return error instanceof ApiError ? error.message : 'Bilinmeyen hata'
}
