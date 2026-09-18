import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, Handshake, TrendingUp, Users, Wallet } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { date, money } from '@/lib/format'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge, Button, Card, CardBody, CardHeader, EmptyState, Field, Input,
  LoadingBlock, Modal, Stat, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

interface AffiliateData {
  stats: {
    affiliate: { id: number; code: string; balance: string; withdrawn: string; active: boolean; commission_rate: string }
    visitors: number
    signups: number
    conversions: number
    pending_total: string
    cleared_total: string
    paid_total: string
    referral_url: string
  }
  commissions: { id: number; amount: string; date: string; status: string; description: string }[]
  withdrawals: { id: number; amount: string; method: string; status: string; date: string }[]
}

export default function ClientAffiliate() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [withdrawOpen, setWithdrawOpen] = useState(false)
  const [amount, setAmount] = useState('')
  const [iban, setIban] = useState('')

  const { data, isLoading, error } = useQuery({
    queryKey: ['client', 'affiliate'],
    queryFn: () => fetchData<AffiliateData>('/client/affiliate'),
    retry: false,
  })

  const activate = useMutation({
    mutationFn: () => api.post('/client/affiliate/activate'),
    onSuccess: () => {
      toast.success(t('Ortaklık hesabınız açıldı'))
      void queryClient.invalidateQueries({ queryKey: ['client', 'affiliate'] })
    },
    onError: (caught) =>
      toast.error(t('Hesap açılamadı'), caught instanceof ApiError ? caught.message : ''),
  })

  const withdraw = useMutation({
    mutationFn: () =>
      api.post('/client/affiliate/withdraw', {
        amount,
        method: 'bank_transfer',
        details: { iban },
      }),
    onSuccess: () => {
      toast.success(t('Ödeme talebiniz alındı'))
      setWithdrawOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['client', 'affiliate'] })
    },
    onError: (caught) =>
      toast.error(t('Talep gönderilemedi'), caught instanceof ApiError ? caught.message : ''),
  })

  if (isLoading) {
    return (
      <Card>
        <LoadingBlock rows={6} />
      </Card>
    )
  }

  if (error || !data) {
    return (
      <>
        <PageHeader title={t('Ortaklık Programı')} />
        <Card>
          <EmptyState
            icon={<Handshake className="size-5" />}
            title={t('Ortaklık programına katılın')}
            description={t('Getirdiğiniz her müşteri için komisyon kazanın. Katılmak ücretsizdir.')}
            action={
              <Button onClick={() => activate.mutate()} loading={activate.isPending}>
                {t('Hemen katıl')}</Button>
            }
          />
        </Card>
      </>
    )
  }

  const { stats } = data

  return (
    <>
      <PageHeader
        title={t('Ortaklık Programı')}
        description={t('Komisyon oranınız: %{0}', { 0: Number(stats.affiliate.commission_rate).toFixed(0) })}
        actions={
          <Button
            variant="accent"
            disabled={Number(stats.affiliate.balance) <= 0}
            onClick={() => setWithdrawOpen(true)}
          >
            <Wallet className="size-4" />
            {t('Ödeme talep et')}</Button>
        }
      />

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Stat label={t('Bakiye')} value={money(stats.affiliate.balance)} icon={<Wallet className="size-5" />} tone="success" />
        <Stat label={t('Ziyaretçi')} value={stats.visitors} icon={<TrendingUp className="size-5" />} />
        <Stat label={t('Kayıt olan')} value={stats.signups} icon={<Users className="size-5" />} tone="info" />
        <Stat label={t('Bekleyen komisyon')} value={money(stats.pending_total)} tone="warning" />
      </div>

      <Card className="mt-6">
        <CardHeader
          title={t('Referans bağlantınız')}
          description={t('Bu bağlantıyla gelen ziyaretçiler size atanır.')}
        />
        <CardBody>
          <div className="flex flex-wrap gap-2">
            <label htmlFor="referral-url" className="sr-only">
              {t('Referans bağlantınız')}</label>
            <Input
              id="referral-url"
              readOnly
              value={stats.referral_url}
              className="min-w-[16rem] flex-1 font-mono text-sm"
            />
            <Button
              variant="outline"
              onClick={() => {
                void navigator.clipboard.writeText(stats.referral_url)
                toast.success(t('Bağlantı kopyalandı'))
              }}
            >
              <Copy className="size-4" />
              {t('Kopyala')}</Button>
          </div>
        </CardBody>
      </Card>

      <div className="mt-6 grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader title={t('Komisyonlar')} />
          {(data.commissions ?? []).length === 0 ? (
            <CardBody>
              <p className="muted-text text-sm">{t('Henüz komisyon kaydı yok.')}</p>
            </CardBody>
          ) : (
            <ul className="divide-y divide-[var(--border)]">
              {(data.commissions ?? []).slice(0, 10).map((commission) => (
                <li key={commission.id} className="flex items-center justify-between gap-3 px-5 py-3">
                  <div className="min-w-0">
                    <p className="truncate text-sm">{commission.description}</p>
                    <p className="muted-text text-xs">{date(commission.date)}</p>
                  </div>
                  <span className="tabular text-sm font-medium">{money(commission.amount)}</span>
                  <Badge tone={commission.status === 'cleared' ? 'success' : commission.status === 'paid' ? 'info' : 'warning'}>
                    {commission.status === 'cleared'
                      ? t('Onaylandı')
                      : commission.status === 'paid'
                        ? t('Ödendi')
                        : t('Beklemede')}
                  </Badge>
                </li>
              ))}
            </ul>
          )}
        </Card>

        <Card>
          <CardHeader title={t('Ödeme talepleri')} />
          {(data.withdrawals ?? []).length === 0 ? (
            <CardBody>
              <p className="muted-text text-sm">{t('Henüz ödeme talebiniz yok.')}</p>
            </CardBody>
          ) : (
            <ul className="divide-y divide-[var(--border)]">
              {(data.withdrawals ?? []).map((item) => (
                <li key={item.id} className="flex items-center justify-between gap-3 px-5 py-3">
                  <span className="muted-text text-sm">{date(item.date)}</span>
                  <span className="tabular text-sm font-medium">{money(item.amount)}</span>
                  <Badge tone={item.status === 'paid' ? 'success' : item.status === 'rejected' ? 'danger' : 'warning'}>
                    {item.status === 'paid' ? t('Ödendi') : item.status === 'rejected' ? t('Reddedildi') : t('Beklemede')}
                  </Badge>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>

      <Modal
        open={withdrawOpen}
        onClose={() => setWithdrawOpen(false)}
        title={t('Ödeme talebi')}
        description={t('Kullanılabilir bakiye: {0}', { 0: money(stats.affiliate.balance) })}
        footer={
          <>
            <Button variant="ghost" onClick={() => setWithdrawOpen(false)}>
              {t('Vazgeç')}</Button>
            <Button
              onClick={() => withdraw.mutate()}
              loading={withdraw.isPending}
              disabled={!amount || iban.length < 20}
            >
              {t('Talebi gönder')}</Button>
          </>
        }
      >
        <div className="space-y-4">
          <Field label={t('Tutar')} htmlFor="amount" required>
            <Input
              id="amount"
              inputMode="decimal"
              value={amount}
              onChange={(event) => setAmount(event.target.value)}
            />
          </Field>
          <Field label="IBAN" htmlFor="iban" required hint={t('Ödeme bu hesaba yapılacaktır.')}>
            <Input
              id="iban"
              value={iban}
              placeholder={t('TR00 0000 0000 0000 0000 0000 00')}
              onChange={(event) => setIban(event.target.value)}
              className="font-mono"
            />
          </Field>
        </div>
      </Modal>
    </>
  )
}
