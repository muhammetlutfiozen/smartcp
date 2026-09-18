import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Download, Plus, Trash2, Wallet, CreditCard, Mail, XCircle, Undo2 } from 'lucide-react'
import { api, download, fetchData, ApiError } from '@/lib/api'
import { date, money } from '@/lib/format'
import { status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { useAuth } from '@/hooks/useAuth'
import {
  Badge, Button, Card, CardBody, CardHeader, Checkbox, Field, Input, LoadingBlock,
  Modal, useToast,
} from '@/components/ui'

interface Invoice {
  id: number
  number: string
  status: string
  client_id: number
  invoice_date: string
  due_date: string
  date_paid: string | null
  subtotal: string
  tax: string
  tax_rate: string
  credit: string
  total: string
  amount_paid: string
  currency: string
  notes: string
  admin_notes: string
  payment_method: string
  client?: { id: number; first_name: string; last_name: string; company_name: string; email: string }
  items: { id: number; description: string; quantity: number; amount: string; type: string }[]
  transactions: { id: number; gateway: string; date: string; amount_in: string; transaction_id: string; refunded: boolean }[]
}

export default function AdminInvoiceDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const [payOpen, setPayOpen] = useState(false)
  const [refundOf, setRefundOf] = useState<number | null>(null)
  const [itemOpen, setItemOpen] = useState(false)
  const [itemForm, setItemForm] = useState({
    description: '',
    quantity: 1,
    unit_amount: '0',
    taxed: true,
  })

  const { data: invoice, isLoading } = useQuery({
    queryKey: ['admin', 'invoice', id],
    queryFn: () => fetchData<Invoice>(`/admin/invoices/${id}`),
    enabled: !!id,
  })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['admin', 'invoice', id] })

  const saveItem = useMutation({
    mutationFn: () =>
      api.post(`/admin/invoices/${id}/items`, {
        description: itemForm.description,
        quantity: Number(itemForm.quantity) || 1,
        unit_amount: itemForm.unit_amount,
        taxed: itemForm.taxed,
        type: 'item',
      }),
    onSuccess: () => {
      toast.success('Kalem eklendi', 'Fatura toplamı yeniden hesaplandı.')
      setItemOpen(false)
      setItemForm({ description: '', quantity: 1, unit_amount: '0', taxed: true })
      void invalidate()
    },
    onError: (error) =>
      toast.error('Kalem eklenemedi', error instanceof ApiError ? error.message : ''),
  })

  const deleteItem = useMutation({
    mutationFn: (itemID: number) => api.delete(`/admin/invoices/${id}/items/${itemID}`),
    onSuccess: () => {
      toast.success('Kalem silindi')
      void invalidate()
    },
    onError: (error) =>
      toast.error('Kalem silinemedi', error instanceof ApiError ? error.message : ''),
  })

  async function savePDF() {
    try {
      await download(`/admin/invoices/${id}/pdf`)
    } catch (error) {
      toast.error('PDF alınamadı', error instanceof ApiError ? error.message : '')
    }
  }

  const capture = useMutation({
    mutationFn: () => api.post(`/admin/invoices/${id}/capture`),
    onSuccess: () => {
      toast.success('Tahsilat denendi')
      void invalidate()
    },
    onError: (error) =>
      toast.error('Tahsilat başarısız', error instanceof ApiError ? error.message : ''),
  })

  const applyCredit = useMutation({
    mutationFn: () => api.post(`/admin/invoices/${id}/credit`),
    onSuccess: () => {
      toast.success('Bakiye uygulandı')
      void invalidate()
    },
    onError: (error) =>
      toast.error('Uygulanamadı', error instanceof ApiError ? error.message : ''),
  })

  const sendEmail = useMutation({
    mutationFn: () => api.post(`/admin/invoices/${id}/email`),
    onSuccess: () => toast.success('Fatura e-postası gönderildi'),
  })

  const cancel = useMutation({
    mutationFn: () => api.post(`/admin/invoices/${id}/cancel`),
    onSuccess: () => {
      toast.success('Fatura iptal edildi')
      void invalidate()
    },
    onError: (error) =>
      toast.error('İptal edilemedi', error instanceof ApiError ? error.message : ''),
  })

  if (isLoading || !invoice) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const info = status('invoice', invoice.status)
  const balance = Number(invoice.total) - Number(invoice.amount_paid)
  // A settled invoice is a financial record: lines stay frozen once it is paid.
  const editable =
    can('invoices.edit') && invoice.status !== 'paid' && invoice.status !== 'refunded'
  const clientName =
    invoice.client?.company_name ||
    `${invoice.client?.first_name ?? ''} ${invoice.client?.last_name ?? ''}`.trim()

  return (
    <>
      <PageHeader
        title={`Fatura ${invoice.number}`}
        description={
          <Link to={`/admin/musteriler/${invoice.client_id}`} className="hover:underline">
            {clientName}
          </Link>
        }
        breadcrumb={
          <Link to="/admin/faturalar" className="hover:underline">
            ← Faturalar
          </Link>
        }
        actions={
          <>
            <Badge tone={info.tone}>{info.label}</Badge>
            <Button variant="outline" size="sm" onClick={savePDF}>
              <Download className="size-4" />
              PDF indir
            </Button>
          </>
        }
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader
            title="Fatura kalemleri"
            description={`Düzenlenme ${date(invoice.invoice_date)} · Vade ${date(invoice.due_date)}`}
            action={
              editable && (
                <Button variant="secondary" size="sm" onClick={() => setItemOpen(true)}>
                  <Plus className="size-4" /> Kalem ekle
                </Button>
              )
            }
          />
          <div className="overflow-x-auto">
            <table className="w-full min-w-max text-sm">
              <thead>
                <tr className="border-b border-[var(--border)]">
                  <th className="data-label px-5 py-2.5 text-left">Açıklama</th>
                  <th className="data-label px-5 py-2.5 text-left">Tür</th>
                  <th className="data-label px-5 py-2.5 text-right">Tutar</th>
                  {editable && <th className="w-12" />}
                </tr>
              </thead>
              <tbody>
                {(invoice.items ?? []).map((item) => (
                  <tr key={item.id} className="border-b border-[var(--border)] last:border-0">
                    <td className="px-5 py-3">{item.description}</td>
                    <td className="muted-text px-5 py-3 font-mono text-xs">{item.type}</td>
                    <td className="tabular px-5 py-3 text-right">
                      {money(item.amount, invoice.currency)}
                    </td>
                    {editable && (
                      <td className="px-2 py-3 text-right">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => deleteItem.mutate(item.id)}
                          aria-label={`${item.description} kalemini sil`}
                        >
                          <Trash2 className="size-4" />
                        </Button>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="space-y-2 border-t border-[var(--border)] px-5 py-4">
            <Row label="Ara toplam" value={money(invoice.subtotal, invoice.currency)} />
            {Number(invoice.tax) > 0 && (
              <Row
                label={`KDV (%${Number(invoice.tax_rate).toFixed(0)})`}
                value={money(invoice.tax, invoice.currency)}
              />
            )}
            {Number(invoice.credit) > 0 && (
              <Row label="Kullanılan bakiye" value={`− ${money(invoice.credit, invoice.currency)}`} />
            )}
            <div className="flex justify-between border-t border-[var(--border)] pt-2 font-semibold">
              <span>Toplam</span>
              <span className="tabular">{money(invoice.total, invoice.currency)}</span>
            </div>
            <Row label="Ödenen" value={money(invoice.amount_paid, invoice.currency)} />
            {balance > 0 && (
              <Row label="Kalan" value={money(balance, invoice.currency)} emphasis />
            )}
          </div>
        </Card>

        <div className="space-y-6">
          <Card>
            <CardHeader title="İşlemler" />
            <CardBody className="space-y-2">
              {can('invoices.capture') && invoice.status === 'unpaid' && (
                <>
                  <Button className="w-full justify-start" onClick={() => setPayOpen(true)}>
                    <Wallet className="size-4" />
                    Ödeme kaydet
                  </Button>
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    loading={capture.isPending}
                    onClick={() => capture.mutate()}
                  >
                    <CreditCard className="size-4" />
                    Kayıtlı karttan çek
                  </Button>
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    loading={applyCredit.isPending}
                    onClick={() => applyCredit.mutate()}
                  >
                    <Wallet className="size-4" />
                    Bakiyeyi uygula
                  </Button>
                </>
              )}
              <Button
                variant="outline"
                className="w-full justify-start"
                loading={sendEmail.isPending}
                onClick={() => sendEmail.mutate()}
              >
                <Mail className="size-4" />
                E-posta gönder
              </Button>
              {can('invoices.edit') && invoice.status === 'unpaid' && (
                <Button
                  variant="ghost"
                  className="w-full justify-start text-[var(--danger)]"
                  loading={cancel.isPending}
                  onClick={() => cancel.mutate()}
                >
                  <XCircle className="size-4" />
                  Faturayı iptal et
                </Button>
              )}
            </CardBody>
          </Card>

          <Card>
            <CardHeader title="Ödeme işlemleri" />
            {(invoice.transactions ?? []).length === 0 ? (
              <CardBody>
                <p className="muted-text text-sm">Henüz ödeme yok.</p>
              </CardBody>
            ) : (
              <ul className="divide-y divide-[var(--border)]">
                {(invoice.transactions ?? []).map((transaction) => (
                  <li key={transaction.id} className="px-5 py-3">
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-sm font-medium">
                        {money(transaction.amount_in, invoice.currency)}
                      </span>
                      {can('invoices.refund') && !transaction.refunded && (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => setRefundOf(transaction.id)}
                        >
                          <Undo2 className="size-3.5" />
                          İade
                        </Button>
                      )}
                      {transaction.refunded && <Badge tone="info">İade edildi</Badge>}
                    </div>
                    <p className="muted-text text-xs">
                      {date(transaction.date)} · {transaction.gateway}
                    </p>
                    {transaction.transaction_id && (
                      <p className="muted-text font-mono text-xs break-all">
                        {transaction.transaction_id}
                      </p>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
      </div>

      <PaymentModal
        open={payOpen}
        onClose={() => setPayOpen(false)}
        invoiceId={invoice.id}
        balance={balance}
        currency={invoice.currency}
        onDone={invalidate}
      />
      <RefundModal
        transactionId={refundOf}
        onClose={() => setRefundOf(null)}
        currency={invoice.currency}
        onDone={invalidate}
      />
      <Modal
        open={itemOpen}
        onClose={() => setItemOpen(false)}
        title="Fatura kalemi ekle"
        description="Kalem eklendiğinde vergi ve toplam yeniden hesaplanır."
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setItemOpen(false)}>
              Vazgeç
            </Button>
            <Button
              loading={saveItem.isPending}
              disabled={!itemForm.description.trim()}
              onClick={() => saveItem.mutate()}
            >
              Ekle
            </Button>
          </div>
        }
      >
        <div className="space-y-4">
          <Field label="Açıklama" htmlFor="ii-desc" required>
            <Input
              id="ii-desc"
              value={itemForm.description}
              onChange={(event) =>
                setItemForm({ ...itemForm, description: event.target.value })
              }
            />
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Adet" htmlFor="ii-qty">
              <Input
                id="ii-qty"
                type="number"
                min={1}
                value={itemForm.quantity}
                onChange={(event) =>
                  setItemForm({ ...itemForm, quantity: Number(event.target.value) })
                }
              />
            </Field>
            <Field label="Birim tutar" htmlFor="ii-amount">
              <Input
                id="ii-amount"
                value={itemForm.unit_amount}
                onChange={(event) =>
                  setItemForm({ ...itemForm, unit_amount: event.target.value })
                }
              />
            </Field>
          </div>
          <Checkbox
            label="Vergiye tabi"
            checked={itemForm.taxed}
            onChange={(event) => setItemForm({ ...itemForm, taxed: event.target.checked })}
          />
        </div>
      </Modal>

    </>
  )
}

function Row({ label, value, emphasis }: { label: string; value: string; emphasis?: boolean }) {
  return (
    <div className="flex justify-between text-sm">
      <span className="muted-text">{label}</span>
      <span className={emphasis ? 'tabular font-semibold text-[var(--danger)]' : 'tabular'}>
        {value}
      </span>
    </div>
  )
}

function PaymentModal({
  open, onClose, invoiceId, balance, currency, onDone,
}: {
  open: boolean
  onClose: () => void
  invoiceId: number
  balance: number
  currency: string
  onDone: () => void
}) {
  const toast = useToast()
  const [amount, setAmount] = useState(balance.toFixed(2))
  const [gateway, setGateway] = useState('banktransfer')
  const [reference, setReference] = useState('')

  const mutation = useMutation({
    mutationFn: () =>
      api.post(`/admin/invoices/${invoiceId}/payments`, {
        amount,
        gateway,
        transaction_id: reference,
      }),
    onSuccess: () => {
      toast.success('Ödeme kaydedildi')
      onClose()
      onDone()
    },
    onError: (error) =>
      toast.error('Kaydedilemedi', error instanceof ApiError ? error.message : ''),
  })

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="Ödeme kaydet"
      description={`Kalan tutar: ${money(balance, currency)}`}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Vazgeç
          </Button>
          <Button onClick={() => mutation.mutate()} loading={mutation.isPending}>
            Kaydet
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="Tutar" htmlFor="pay-amount" required>
          <Input
            id="pay-amount"
            inputMode="decimal"
            value={amount}
            onChange={(event) => setAmount(event.target.value)}
          />
        </Field>
        <Field label="Ödeme yöntemi" htmlFor="pay-gateway" required>
          <Input
            id="pay-gateway"
            value={gateway}
            onChange={(event) => setGateway(event.target.value)}
          />
        </Field>
        <Field label="Referans / dekont no" htmlFor="pay-ref">
          <Input
            id="pay-ref"
            value={reference}
            onChange={(event) => setReference(event.target.value)}
          />
        </Field>
      </div>
    </Modal>
  )
}

function RefundModal({
  transactionId, onClose, currency, onDone,
}: {
  transactionId: number | null
  onClose: () => void
  currency: string
  onDone: () => void
}) {
  const toast = useToast()
  const [amount, setAmount] = useState('')
  const [reason, setReason] = useState('')
  const [toCredit, setToCredit] = useState(false)

  const mutation = useMutation({
    mutationFn: () =>
      api.post(`/admin/transactions/${transactionId}/refund`, {
        amount: amount || '0',
        reason,
        to_credit: toCredit,
      }),
    onSuccess: () => {
      toast.success('İade işlendi')
      onClose()
      onDone()
    },
    onError: (error) =>
      toast.error('İade başarısız', error instanceof ApiError ? error.message : ''),
  })

  return (
    <Modal
      open={!!transactionId}
      onClose={onClose}
      title="İade işlemi"
      description={`Para birimi: ${currency}`}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Vazgeç
          </Button>
          <Button
            variant="danger"
            onClick={() => mutation.mutate()}
            loading={mutation.isPending}
            disabled={reason.length < 3}
          >
            İade et
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="Tutar" htmlFor="refund-amount" hint="Boş bırakırsanız tamamı iade edilir.">
          <Input
            id="refund-amount"
            inputMode="decimal"
            value={amount}
            onChange={(event) => setAmount(event.target.value)}
          />
        </Field>
        <Field label="İade sebebi" htmlFor="refund-reason" required>
          <Input
            id="refund-reason"
            value={reason}
            onChange={(event) => setReason(event.target.value)}
          />
        </Field>
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="size-4 accent-[var(--primary)]"
            checked={toCredit}
            onChange={(event) => setToCredit(event.target.checked)}
          />
          Müşteri bakiyesine iade et (ödeme sağlayıcısına gitmez)
        </label>
      </div>
    </Modal>
  )
}
