import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { Check, FileText, Printer } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge,
  Button,
  Card,
  EmptyState,
  LoadingBlock,
  Modal,
  useToast,
  type Tone,
} from '@/components/ui'
import { ApiError, api, download, fetchData } from '@/lib/api'
import { date, money } from '@/lib/format'
import { t } from '@/i18n'

interface QuoteItem {
  id: number
  description: string
  quantity: number
  unit_price: string
}

interface Quote {
  id: number
  number: string
  subject: string
  stage: string
  valid_until: string
  date_created: string
  subtotal: string
  tax: string
  tax2: string
  total: string
  currency: string
  proposal: string
  customer_notes: string
  invoice_id: number
  items: QuoteItem[] | null
}

const STAGES: Record<string, { label: string; tone: Tone }> = {
  draft: { label: t('Taslak'), tone: 'neutral' },
  delivered: { label: t('İletildi'), tone: 'info' },
  on_hold: { label: t('Beklemede'), tone: 'warning' },
  accepted: { label: t('Kabul Edildi'), tone: 'success' },
  lost: { label: t('Kaybedildi'), tone: 'danger' },
  dead: { label: t('Kapandı'), tone: 'neutral' },
}

export default function ClientQuotes() {
  const toast = useToast()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [open, setOpen] = useState<Quote | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['client-quotes'],
    queryFn: () => fetchData<Quote[]>('/client/quotes'),
  })

  const accept = useMutation({
    mutationFn: (id: number) =>
      api.post<{ invoice: { id: number } }>(`/client/quotes/${id}/accept`),
    onSuccess: ({ data: result }) => {
      toast.success(t('Teklif kabul edildi'), t('Faturanız oluşturuldu.'))
      queryClient.invalidateQueries({ queryKey: ['client-quotes'] })
      setOpen(null)
      if (result?.invoice?.id) navigate(`/panel/invoices/${result.invoice.id}`)
    },
    onError: (error) =>
      toast.error(t('Teklif kabul edilemedi'), error instanceof ApiError ? error.message : ''),
  })

  async function printQuote(quote: Quote) {
    try {
      await download(`/client/quotes/${quote.id}/pdf`)
    } catch (error) {
      toast.error(t('PDF alınamadı'), error instanceof ApiError ? error.message : '')
    }
  }

  const quotes = data ?? []

  return (
    <>
      <PageHeader title={t('Tekliflerim')} description={t('Size iletilen fiyat teklifleri.')} />

      {isLoading ? (
        <LoadingBlock />
      ) : quotes.length === 0 ? (
        <Card className="p-6">
          <EmptyState
            icon={<FileText className="size-6" />}
            title={t('Teklif yok')}
            description={t('Hazırlanan bir teklif olduğunda burada görünecek.')}
          />
        </Card>
      ) : (
        <div className="space-y-3">
          {quotes.map((quote) => {
            const stage = STAGES[quote.stage] ?? { label: quote.stage, tone: 'neutral' }
            const expired = new Date(quote.valid_until).getTime() < Date.now()
            return (
              <Card key={quote.id} className="flex flex-wrap items-center gap-4 p-4">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <h3 className="font-semibold">{quote.subject || quote.number}</h3>
                    <Badge tone={stage.tone}>{stage.label}</Badge>
                    {expired && quote.stage !== 'accepted' && (
                      <Badge tone="danger">{t('Süresi doldu')}</Badge>
                    )}
                  </div>
                  <p className="muted-text mt-1 text-sm">
                    {quote.number} · {date(quote.date_created)} {t('· Geçerlilik:')}{' '}
                    {date(quote.valid_until)}
                  </p>
                </div>
                <span className="tabular font-semibold">
                  {money(quote.total, quote.currency)}
                </span>
                <Button variant="secondary" size="sm" onClick={() => setOpen(quote)}>
                  {t('Görüntüle')}</Button>
              </Card>
            )
          })}
        </div>
      )}

      <Modal
        open={!!open}
        onClose={() => setOpen(null)}
        title={open ? `${open.number} — ${open.subject}` : ''}
        size="lg"
        footer={
          open && (
            <div className="flex flex-wrap justify-end gap-2">
              <Button variant="secondary" onClick={() => printQuote(open)}>
                <Printer className="size-4" /> {t('PDF indir')}</Button>
              {open.stage !== 'accepted' && (
                <Button
                  loading={accept.isPending}
                  onClick={() => accept.mutate(open.id)}
                >
                  <Check className="size-4" /> {t('Teklifi kabul et')}</Button>
              )}
            </div>
          )
        }
      >
        {open && (
          <div className="space-y-4">
            {open.proposal && (
              <p className="whitespace-pre-line text-sm">{open.proposal}</p>
            )}

            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-[var(--border)] text-left">
                    <th className="py-2 font-medium">{t('Açıklama')}</th>
                    <th className="py-2 text-right font-medium">{t('Adet')}</th>
                    <th className="py-2 text-right font-medium">{t('Tutar')}</th>
                  </tr>
                </thead>
                <tbody>
                  {(open.items ?? []).map((item) => (
                    <tr key={item.id} className="border-b border-[var(--border)]">
                      <td className="py-2">{item.description}</td>
                      <td className="tabular py-2 text-right">{item.quantity}</td>
                      <td className="tabular py-2 text-right">
                        {money(item.unit_price, open.currency)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <dl className="ml-auto w-full max-w-xs space-y-1 text-sm">
              <Row label={t('Ara toplam')} value={money(open.subtotal, open.currency)} />
              {Number.parseFloat(open.tax) > 0 && (
                <Row label={t('Vergi')} value={money(open.tax, open.currency)} />
              )}
              {Number.parseFloat(open.tax2) > 0 && (
                <Row label={t('Vergi 2')} value={money(open.tax2, open.currency)} />
              )}
              <div className="flex justify-between border-t border-[var(--border)] pt-1 font-semibold">
                <dt>{t('Genel toplam')}</dt>
                <dd className="tabular">{money(open.total, open.currency)}</dd>
              </div>
            </dl>

            {open.customer_notes && (
              <div className="rounded-lg bg-[var(--surface-2)] p-3 text-sm">
                <p className="font-medium">{t('Notlar')}</p>
                <p className="mt-1 whitespace-pre-line">{open.customer_notes}</p>
              </div>
            )}
          </div>
        )}
      </Modal>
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
