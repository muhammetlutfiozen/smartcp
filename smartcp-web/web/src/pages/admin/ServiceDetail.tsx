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
  Badge, Button, Card, CardBody, CardHeader, LoadingBlock, Modal, ProgressBar, useToast,
} from '@/components/ui'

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

  // Opening the customer's panel is the everyday support action. The tab is
  // opened before the request so the browser does not block it as a pop-up.
  const openPanel = useMutation({
    mutationFn: async () => {
      const tab = window.open('', '_blank', 'noopener,noreferrer')
      try {
        const result = await api.post<{ url: string }>(`/admin/services/${id}/login`)
        if (tab) tab.location.href = result.data.url
        else window.open(result.data.url, '_blank', 'noopener,noreferrer')
      } catch (error) {
        tab?.close()
        throw error
      }
    },
    onError: (error) =>
      toast.error('Panele girilemedi', error instanceof ApiError ? error.message : ''),
  })

  const action = useMutation({
    mutationFn: (payload: { action: string; reason?: string }) =>
      api.post(`/admin/services/${id}/action`, payload),
    onSuccess: () => {
      toast.success('İşlem tamamlandı')
      setConfirm(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'service', id] })
    },
    onError: (error) =>
      toast.error('İşlem başarısız', error instanceof ApiError ? error.message : ''),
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
        title={service.domain || 'Hizmet'}
        description={`${service.product?.name ?? ''} · ${clientName}`}
        breadcrumb={
          <Link to="/admin/hizmetler" className="hover:underline">
            ← Hizmetler
          </Link>
        }
        actions={
          <>
            <Badge tone={info.tone} dot>
              {info.label}
            </Badge>
            {can('services.provision') && service.status === 'active' && (
              <Button
                variant="outline"
                loading={openPanel.isPending}
                onClick={() => openPanel.mutate()}
                title="Müşterinin kontrol paneline giriş"
              >
                <LogIn className="size-4" />
                Panele gir
              </Button>
            )}
          </>
        }
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Card>
            <CardHeader title="Hizmet bilgileri" />
            <CardBody>
              <dl className="grid gap-x-6 gap-y-4 sm:grid-cols-2">
                <Detail label="Alan adı" value={service.domain || '—'} mono />
                <Detail label="Kullanıcı adı" value={service.username || '—'} mono />
                <Detail
                  label="Panel şifresi"
                  value={showPassword ? data.password || '—' : '••••••••'}
                  mono
                  action={
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={showPassword ? 'Şifreyi gizle' : 'Şifreyi göster'}
                      onClick={() => setShowPassword((value) => !value)}
                    >
                      {showPassword ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                    </Button>
                  }
                />
                <Detail label="Uzak kimlik" value={service.remote_id || '—'} mono />
                <Detail label="Sunucu" value={service.server?.name ?? 'Atanmamış'} />
                <Detail label="Modül" value={service.product?.module ?? '—'} />
                <Detail label="IP adresi" value={service.dedicated_ip || '—'} mono />
                <Detail label="Faturalama" value={cycleLabel(service.billing_cycle)} />
                <Detail label="Tutar" value={money(service.recurring_amount, service.currency)} />
                <Detail label="Kayıt" value={date(service.reg_date)} />
                <Detail label="Sonraki ödeme" value={date(service.next_due_date)} />
                {service.suspend_reason && (
                  <Detail label="Askı sebebi" value={service.suspend_reason} wide />
                )}
              </dl>
            </CardBody>
          </Card>

          {service.config_options && service.config_options.length > 0 && (
            <Card>
              <CardHeader title="Yapılandırılabilir seçenekler" />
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
              <CardHeader title="Kaynak kullanımı" />
              <CardBody className="grid gap-6 sm:grid-cols-2">
                <ProgressBar
                  value={usageRatio(service.disk_usage_mb, service.disk_limit_mb)}
                  label={`Disk: ${megabytes(service.disk_usage_mb)} / ${megabytes(service.disk_limit_mb)}`}
                />
                <ProgressBar
                  value={usageRatio(service.bw_usage_mb, service.bw_limit_mb)}
                  label={`Trafik: ${megabytes(service.bw_usage_mb)} / ${megabytes(service.bw_limit_mb)}`}
                />
              </CardBody>
            </Card>
          )}
        </div>

        <Card>
          <CardHeader title="Modül işlemleri" description="Sunucu üzerinde çalıştırılır." />
          <CardBody className="space-y-2">
            {!mayProvision && (
              <p className="muted-text text-sm">Bu işlemler için yetkiniz yok.</p>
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
                    Hizmeti oluştur
                  </Button>
                )}
                {service.status === 'active' && (
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    onClick={() => setConfirm('suspend')}
                  >
                    <Pause className="size-4" />
                    Askıya al
                  </Button>
                )}
                {service.status === 'suspended' && (
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    loading={action.isPending}
                    onClick={() => action.mutate({ action: 'unsuspend' })}
                  >
                    <Play className="size-4" />
                    Askıdan çıkar
                  </Button>
                )}
                <Button
                  variant="outline"
                  className="w-full justify-start"
                  loading={action.isPending}
                  onClick={() => action.mutate({ action: 'change_password' })}
                >
                  <KeyRound className="size-4" />
                  Şifreyi sıfırla
                </Button>
                <Button
                  variant="outline"
                  className="w-full justify-start"
                  loading={action.isPending}
                  onClick={() => action.mutate({ action: 'change_package' })}
                >
                  <RefreshCw className="size-4" />
                  Paketi yeniden uygula
                </Button>
                {service.status !== 'terminated' && (
                  <Button
                    variant="ghost"
                    className="w-full justify-start text-[var(--danger)]"
                    onClick={() => setConfirm('terminate')}
                  >
                    <Trash2 className="size-4" />
                    Sonlandır
                  </Button>
                )}
              </>
            )}
          </CardBody>
        </Card>
      </div>

      <Modal
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title={confirm === 'terminate' ? 'Hizmeti sonlandır' : 'Hizmeti askıya al'}
        description={
          confirm === 'terminate'
            ? 'Sunucudaki hesap ve tüm veriler kalıcı olarak silinir. Bu işlem geri alınamaz.'
            : 'Hizmet sunucu üzerinde erişime kapatılacak.'
        }
        footer={
          <>
            <Button variant="ghost" onClick={() => setConfirm(null)}>
              Vazgeç
            </Button>
            <Button
              variant="danger"
              loading={action.isPending}
              onClick={() =>
                action.mutate({
                  action: confirm ?? '',
                  reason: 'Yönetici tarafından yapıldı',
                })
              }
            >
              {confirm === 'terminate' ? 'Evet, sonlandır' : 'Askıya al'}
            </Button>
          </>
        }
      >
        <p className="text-sm">
          <strong>{service.domain}</strong> hizmeti için bu işlemi onaylıyor musunuz?
        </p>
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
