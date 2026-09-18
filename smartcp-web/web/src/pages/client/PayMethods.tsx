import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { CreditCard, Trash2 } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { Badge, Button, Card, EmptyState, LoadingBlock, useToast } from '@/components/ui'
import { t } from '@/i18n'

interface PayMethod {
  id: number
  gateway: string
  type: string
  description: string
  card_type: string
  last_four: string
  expiry_month: number
  expiry_year: number
  is_default: boolean
  valid: boolean
}

export default function ClientPayMethods() {
  const toast = useToast()
  const queryClient = useQueryClient()

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'paymethods'],
    queryFn: () => fetchData<PayMethod[]>('/client/paymethods'),
  })

  const remove = useMutation({
    mutationFn: (id: number) => api.delete(`/client/paymethods/${id}`),
    onSuccess: () => {
      toast.success(t('Ödeme yöntemi silindi'))
      void queryClient.invalidateQueries({ queryKey: ['client', 'paymethods'] })
    },
    onError: (error) =>
      toast.error(t('Silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      <PageHeader
        title={t('Ödeme Yöntemleri')}
        description={t('Otomatik yenilemelerde kullanılacak kayıtlı kartlarınız.')}
      />

      <Card>
        {isLoading ? (
          <LoadingBlock rows={3} />
        ) : !data || data.length === 0 ? (
          <EmptyState
            icon={<CreditCard className="size-5" />}
            title={t('Kayıtlı ödeme yönteminiz yok')}
            description={t('Bir fatura ödemesi sırasında kartınızı kaydedebilirsiniz. Kart bilgileriniz ödeme sağlayıcısında saklanır, sistemimizde tutulmaz.')}
          />
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {data.map((method) => (
              <li key={method.id} className="flex flex-wrap items-center gap-3 px-5 py-4">
                <CreditCard className="muted-text size-5 shrink-0" />
                <div className="min-w-0 flex-1">
                  <p className="font-medium">
                    {method.card_type || t('Kart')} •••• {method.last_four}
                  </p>
                  <p className="muted-text text-xs">
                    {t('Son kullanma')}{' '}{String(method.expiry_month).padStart(2, '0')}/{method.expiry_year} ·{' '}
                    {method.gateway}
                  </p>
                </div>
                {method.is_default && <Badge tone="brand">{t('Varsayılan')}</Badge>}
                {!method.valid && <Badge tone="danger">{t('Geçersiz')}</Badge>}
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t('Ödeme yöntemini sil')}
                  onClick={() => remove.mutate(method.id)}
                >
                  <Trash2 className="size-4 text-[var(--danger)]" />
                </Button>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </>
  )
}
