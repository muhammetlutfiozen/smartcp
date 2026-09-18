import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Play, Pause, Trash2, RefreshCw, KeyRound, Eye, EyeOff, LogIn } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { date, megabytes, money, usageRatio } from '@/lib/format'
import { cycleLabel, status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { useAuth } from '@/hooks/useAuth'
import {
  Badge, Button, Card, CardBody, CardHeader, LoadingBlock, Modal, ProgressBar, buttonClass, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

interface ServiceResponse {
  service: {
    id: number
    domain: string
    username: string
    status: string
    remote_id: string
    dedicated_ip: string
    billing_cycle: string
    recurring_amount: string
    currency: string
    reg_date: string
    next_due_date: string
    suspend_reason: string
    disk_usage_mb: number
    disk_limit_mb: number
    bw_usage_mb: number
    bw_limit_mb: number
    client?: { id: number; first_name: string; last_name: string; company_name: string }
    product?: { name: string; module: string }
    server?: { name: string; hostname: string }
    config_options?: { id: number; quantity: number; option?: { friendly_name: string }; value?: { name: string } }[]
  }
  capabilities: string[]
  password: string
}

export default function AdminServiceDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const [confirm, setConfirm] = useState<string | null>(null)
  const [showPassword, setShowPassword] = useState(false)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'service', id],
    queryFn: () => fetchData<ServiceResponse>(`/admin/services/${id}`),
    enabled: !!id,
  })

  const action = useMutation({
    mutationFn: (payload: { action: string; reason?: string }) =>
      api.post(`/admin/services/${id}/action`, payload),
    onSuccess: () => {
      toast.success(t('İşlem tamamlandı'))
      setConfirm(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'service', id] })
    },
    onError: (error) =>
      toast.error(t('İşlem başarısız'), error instanceof ApiError ? error.message : ''),
  })

  if (isLoading || !data) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const { service } = data
  const info = status('service', service.status)
  const clientName =
    service.client?.company_name ||
    `${service.client?.first_name ?? ''} ${service.client?.last_name ?? ''}`.trim()
  const mayProvision = can('services.provision')

  return (
    <>
      <PageHeader
        title={service.domain || t('Hizmet')}
        description={`${service.product?.name ?? ''} · ${clientName}`}
        breadcrumb={
          <Link to="/admin/services" className="hover:underline">
            {t('← Hizmetler')}</Link>
        }
        actions={
          <>
            <Badge tone={info.tone} dot>
              {info.label}
            </Badge>
            {can('services.provision') && service.status === 'active' && (
              <a
                href={`/admin/panel-login/hizmet/${service.id}`}
                target="_blank"
                rel="noopener"
                className={buttonClass('outline')}
                title={t('Müşterinin kontrol paneline giriş')}
              >
                <LogIn className="size-4" />
                {t('Panele gir')}</a>
            )}
          </>
        }
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Card>
            <CardHeader title={t('Hizmet bilgileri')} />
            <CardBody>
              <dl className="grid gap-x-6 gap-y-4 sm:grid-cols-2">
                <Detail label={t('Alan adı')} value={service.domain || '—'} mono />
                <Detail label={t('Kullanıcı adı')} value={service.username || '—'} mono />
                <Detail
                  label={t('Panel şifresi')}
                  value={showPassword ? data.password || '—' : '••••••••'}
                  mono
                  action={
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={showPassword ? t('Şifreyi gizle') : t('Şifreyi göster')}
                      onClick={() => setShowPassword((value) => !value)}
                    >
                      {showPassword ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                    </Button>
                  }
                />
                <Detail label={t('Uzak kimlik')} value={service.remote_id || '—'} mono />
                <Detail label={t('Sunucu')} value={service.server?.name ?? t('Atanmamış')} />
                <Detail label={t('Modül')} value={service.product?.module ?? '—'} />
                <Detail label={t('IP adresi')} value={service.dedicated_ip || '—'} mono />
                <Detail label={t('Faturalama')} value={cycleLabel(service.billing_cycle)} />
                <Detail label={t('Tutar')} value={money(service.recurring_amount, service.currency)} />
                <Detail label={t('Kayıt')} value={date(service.reg_date)} />
                <Detail label={t('Sonraki ödeme')} value={date(service.next_due_date)} />
                {service.suspend_reason && (
                  <Detail label={t('Askı sebebi')} value={service.suspend_reason} wide />
                )}
              </dl>
            </CardBody>
          </Card>

          {service.config_options && service.config_options.length > 0 && (
            <Card>
              <CardHeader title={t('Yapılandırılabilir seçenekler')} />
              <CardBody>
                <dl className="grid gap-3 sm:grid-cols-2">
                  {(service.config_options ?? []).map((option) => (
                    <div key={option.id} className="flex justify-between gap-3">
                      <dt className="muted-text text-sm">{option.option?.friendly_name ?? '—'}</dt>
                      <dd className="text-sm font-medium">
                        {option.value?.name ?? option.quantity}
                      </dd>
                    </div>
                  ))}
                </dl>
              </CardBody>
            </Card>
          )}

          {(service.disk_limit_mb > 0 || service.bw_limit_mb > 0) && (
            <Card>
              <CardHeader title={t('Kaynak kullanımı')} />
              <CardBody className="grid gap-6 sm:grid-cols-2">
                <ProgressBar
                  value={usageRatio(service.disk_usage_mb, service.disk_limit_mb)}
                  label={t('Disk: {0} / {1}', { 0: megabytes(service.disk_usage_mb), 1: megabytes(service.disk_limit_mb) })}
                />
                <ProgressBar
                  value={usageRatio(service.bw_usage_mb, service.bw_limit_mb)}
                  label={t('Trafik: {0} / {1}', { 0: megabytes(service.bw_usage_mb), 1: megabytes(service.bw_limit_mb) })}
                />
              </CardBody>
            </Card>
          )}
        </div>

        <Card>
          <CardHeader title={t('Modül işlemleri')} description={t('Sunucu üzerinde çalıştırılır.')} />
          <CardBody className="space-y-2">
            {!mayProvision && (
              <p className="muted-text text-sm">{t('Bu işlemler için yetkiniz yok.')}</p>
            )}
            {mayProvision && (
              <>
                {service.status === 'pending' && (
                  <Button
                    className="w-full justify-start"
                    loading={action.isPending}
                    onClick={() => action.mutate({ action: 'create' })}
                  >
                    <Play className="size-4" />
                    {t('Hizmeti oluştur')}</Button>
                )}
                {service.status === 'active' && (
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    onClick={() => setConfirm('suspend')}
                  >
                    <Pause className="size-4" />
                    {t('Askıya al')}</Button>
                )}
                {service.status === 'suspended' && (
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    loading={action.isPending}
                    onClick={() => action.mutate({ action: 'unsuspend' })}
                  >
                    <Play className="size-4" />
                    {t('Askıdan çıkar')}</Button>
                )}
                <Button
                  variant="outline"
                  className="w-full justify-start"
                  loading={action.isPending}
                  onClick={() => action.mutate({ action: 'change_password' })}
                >
                  <KeyRound className="size-4" />
                  {t('Şifreyi sıfırla')}</Button>
                <Button
                  variant="outline"
                  className="w-full justify-start"
                  loading={action.isPending}
                  onClick={() => action.mutate({ action: 'change_package' })}
                >
                  <RefreshCw className="size-4" />
                  {t('Paketi yeniden uygula')}</Button>
                {service.status !== 'terminated' && (
                  <Button
                    variant="ghost"
                    className="w-full justify-start text-[var(--danger)]"
                    onClick={() => setConfirm('terminate')}
                  >
                    <Trash2 className="size-4" />
                    {t('Sonlandır')}</Button>
                )}
              </>
            )}
          </CardBody>
        </Card>
      </div>

      <Modal
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title={confirm === 'terminate' ? t('Hizmeti sonlandır') : t('Hizmeti askıya al')}
        description={
          confirm === 'terminate'
            ? t('Sunucudaki hesap ve tüm veriler kalıcı olarak silinir. Bu işlem geri alınamaz.')
            : t('Hizmet sunucu üzerinde erişime kapatılacak.')
        }
        footer={
          <>
            <Button variant="ghost" onClick={() => setConfirm(null)}>
              {t('Vazgeç')}</Button>
            <Button
              variant="danger"
              loading={action.isPending}
              onClick={() =>
                action.mutate({
                  action: confirm ?? '',
                  reason: t('Yönetici tarafından yapıldı'),
                })
              }
            >
              {confirm === 'terminate' ? t('Evet, sonlandır') : t('Askıya al')}
            </Button>
          </>
        }
      >
        <p className="text-sm">
          <strong>{service.domain}</strong> {t('hizmeti için bu işlemi onaylıyor musunuz?')}</p>
      </Modal>
    </>
  )
}

function Detail({
  label, value, mono, wide, action,
}: {
  label: string
  value: string
  mono?: boolean
  wide?: boolean
  action?: React.ReactNode
}) {
  return (
    <div className={wide ? 'sm:col-span-2' : undefined}>
      <dt className="data-label">{label}</dt>
      <dd className="mt-1 flex items-center gap-1">
        <span className={mono ? 'font-mono text-sm break-all' : 'text-sm'}>{value}</span>
        {action}
      </dd>
    </div>
  )
}
