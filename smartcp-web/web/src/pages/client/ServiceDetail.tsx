import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ExternalLink, Power, RotateCcw, Monitor, KeyRound, Ban, HardDrive, Activity,
} from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { date, megabytes, money, usageRatio } from '@/lib/format'
import { cycleLabel, status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge, Button, Card, CardBody, CardHeader, Field, LoadingBlock, Modal,
  ProgressBar, Textarea, Select, useToast,
} from '@/components/ui'
import { AddonPanel, UpgradePanel } from '@/components/ServicePlan'

interface ServiceResponse {
  service: {
    id: number
    domain: string
    status: string
    username: string
    dedicated_ip: string
    ns1: string
    ns2: string
    billing_cycle: string
    recurring_amount: string
    currency: string
    reg_date: string
    next_due_date: string
    disk_usage_mb: number
    disk_limit_mb: number
    bw_usage_mb: number
    bw_limit_mb: number
    product?: { name: string; group?: { name: string } }
  }
  capabilities: string[]
  invoices: { id: number; number: string; total: string; status: string; invoice_date: string; currency: string }[]
}

export default function ClientServiceDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [cancelOpen, setCancelOpen] = useState(false)
  const [cancelReason, setCancelReason] = useState('')
  const [cancelType, setCancelType] = useState('end_of_billing')

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'service', id],
    queryFn: () => fetchData<ServiceResponse>(`/client/services/${id}`),
    enabled: !!id,
  })

  const openPanel = useMutation({
    mutationFn: () => api.post<{ url: string }>(`/client/services/${id}/login`),
    onSuccess: ({ data: result }) => window.open(result.url, '_blank', 'noopener'),
    onError: (error) => toast.error('Panel açılamadı', describe(error)),
  })

  const power = useMutation({
    mutationFn: (action: string) => api.post(`/client/services/${id}/power`, { action }),
    onSuccess: () => toast.success('İşlem gönderildi', 'Sunucunuz kısa süre içinde yanıt verecek.'),
    onError: (error) => toast.error('İşlem başarısız', describe(error)),
  })

  const console_ = useMutation({
    mutationFn: () => api.post<{ url: string }>(`/client/services/${id}/console`),
    onSuccess: ({ data: result }) => window.open(result.url, '_blank', 'noopener'),
    onError: (error) => toast.error('Konsol açılamadı', describe(error)),
  })

  const resetPassword = useMutation({
    mutationFn: () => api.post(`/client/services/${id}/password`, {}),
    onSuccess: () => toast.success('Şifre sıfırlandı', 'Yeni şifre e-posta adresinize gönderildi.'),
    onError: (error) => toast.error('Şifre sıfırlanamadı', describe(error)),
  })

  const cancel = useMutation({
    mutationFn: () =>
      api.post(`/client/services/${id}/cancel`, { reason: cancelReason, type: cancelType }),
    onSuccess: () => {
      toast.success('İptal talebiniz alındı', 'Ekibimiz talebinizi inceleyecek.')
      setCancelOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['client', 'service', id] })
    },
    onError: (error) => toast.error('Talep gönderilemedi', describe(error)),
  })

  if (isLoading || !data) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const { service, capabilities } = data
  const info = status('service', service.status)
  const can = (capability: string) => capabilities.includes(capability)
  const isVPS = can('reboot') || can('console')

  return (
    <>
      <PageHeader
        title={service.domain || service.product?.name || 'Hizmet'}
        description={service.product?.name}
        breadcrumb={
          <Link to="/panel/hizmetler" className="hover:underline">
            ← Hizmetlerim
          </Link>
        }
        actions={
          <>
            <Badge tone={info.tone} dot>
              {info.label}
            </Badge>
            {can('sso') && service.status === 'active' && (
              <Button onClick={() => openPanel.mutate()} loading={openPanel.isPending}>
                <ExternalLink className="size-4" />
                Panele git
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
                <Detail label="Sunucu IP" value={service.dedicated_ip || '—'} mono />
                <Detail label="Paket" value={service.product?.name ?? '—'} />
                <Detail label="Faturalama" value={cycleLabel(service.billing_cycle)} />
                <Detail
                  label="Tutar"
                  value={money(service.recurring_amount, service.currency)}
                />
                <Detail label="Kayıt tarihi" value={date(service.reg_date)} />
                <Detail label="Sonraki ödeme" value={date(service.next_due_date)} />
                {(service.ns1 || service.ns2) && (
                  <Detail
                    label="İsim sunucuları"
                    value={[service.ns1, service.ns2].filter(Boolean).join(', ')}
                    mono
                    wide
                  />
                )}
              </dl>
            </CardBody>
          </Card>

          {(service.disk_limit_mb > 0 || service.bw_limit_mb > 0) && (
            <Card>
              <CardHeader title="Kaynak kullanımı" description="Sunucudan alınan son ölçüm." />
              <CardBody className="grid gap-6 sm:grid-cols-2">
                <div>
                  <div className="muted-text mb-2 flex items-center gap-2 text-sm">
                    <HardDrive className="size-4" /> Disk
                  </div>
                  <ProgressBar
                    value={usageRatio(service.disk_usage_mb, service.disk_limit_mb)}
                    label={`${megabytes(service.disk_usage_mb)} / ${megabytes(service.disk_limit_mb)}`}
                  />
                </div>
                <div>
                  <div className="muted-text mb-2 flex items-center gap-2 text-sm">
                    <Activity className="size-4" /> Trafik
                  </div>
                  <ProgressBar
                    value={usageRatio(service.bw_usage_mb, service.bw_limit_mb)}
                    label={`${megabytes(service.bw_usage_mb)} / ${megabytes(service.bw_limit_mb)}`}
                  />
                </div>
              </CardBody>
            </Card>
          )}

          <AddonPanel serviceID={id ?? ''} active={service.status === 'active'} />

          <UpgradePanel serviceID={id ?? ''} active={service.status === 'active'} />

          <Card>
            <CardHeader title="Bu hizmete ait faturalar" />
            {(data.invoices ?? []).length === 0 ? (
              <CardBody>
                <p className="muted-text text-sm">Henüz fatura yok.</p>
              </CardBody>
            ) : (
              <ul className="divide-y divide-[var(--border)]">
                {(data.invoices ?? []).map((invoice) => {
                  const invoiceInfo = status('invoice', invoice.status)
                  return (
                    <li key={invoice.id}>
                      <Link
                        to={`/panel/faturalar/${invoice.id}`}
                        className="flex items-center justify-between gap-3 px-5 py-3 hover:bg-[var(--muted)]/50"
                      >
                        <span className="font-mono text-sm">{invoice.number}</span>
                        <span className="muted-text tabular hidden text-sm sm:inline">
                          {date(invoice.invoice_date)}
                        </span>
                        <span className="tabular text-sm font-medium">
                          {money(invoice.total, invoice.currency)}
                        </span>
                        <Badge tone={invoiceInfo.tone}>{invoiceInfo.label}</Badge>
                      </Link>
                    </li>
                  )
                })}
              </ul>
            )}
          </Card>
        </div>

        <div className="space-y-6">
          <Card>
            <CardHeader title="İşlemler" />
            <CardBody className="space-y-2">
              {isVPS && service.status === 'active' && (
                <>
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    onClick={() => power.mutate('boot')}
                    loading={power.isPending}
                  >
                    <Power className="size-4" /> Başlat
                  </Button>
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    onClick={() => power.mutate('reboot')}
                    loading={power.isPending}
                  >
                    <RotateCcw className="size-4" /> Yeniden başlat
                  </Button>
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    onClick={() => power.mutate('shutdown')}
                    loading={power.isPending}
                  >
                    <Power className="size-4" /> Kapat
                  </Button>
                  {can('console') && (
                    <Button
                      variant="outline"
                      className="w-full justify-start"
                      onClick={() => console_.mutate()}
                      loading={console_.isPending}
                    >
                      <Monitor className="size-4" /> Konsola bağlan
                    </Button>
                  )}
                </>
              )}

              {can('change_password') && service.status === 'active' && (
                <Button
                  variant="outline"
                  className="w-full justify-start"
                  onClick={() => resetPassword.mutate()}
                  loading={resetPassword.isPending}
                >
                  <KeyRound className="size-4" /> Şifreyi sıfırla
                </Button>
              )}

              {(service.status === 'active' || service.status === 'suspended') && (
                <Button
                  variant="ghost"
                  className="w-full justify-start text-[var(--danger)]"
                  onClick={() => setCancelOpen(true)}
                >
                  <Ban className="size-4" /> İptal talebi oluştur
                </Button>
              )}
            </CardBody>
          </Card>
        </div>
      </div>

      <Modal
        open={cancelOpen}
        onClose={() => setCancelOpen(false)}
        title="Hizmet iptal talebi"
        description="Talebiniz ekibimiz tarafından incelenecek."
        footer={
          <>
            <Button variant="ghost" onClick={() => setCancelOpen(false)}>
              Vazgeç
            </Button>
            <Button
              variant="danger"
              onClick={() => cancel.mutate()}
              loading={cancel.isPending}
              disabled={cancelReason.trim().length < 5}
            >
              İptal talebini gönder
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <Field label="İptal zamanı" htmlFor="cancel-type" required>
            <Select
              id="cancel-type"
              value={cancelType}
              onChange={(event) => setCancelType(event.target.value)}
            >
              <option value="end_of_billing">Fatura dönemi sonunda</option>
              <option value="immediate">Hemen</option>
            </Select>
          </Field>
          <Field
            label="İptal sebebi"
            htmlFor="cancel-reason"
            required
            hint="Hizmetimizi geliştirmemize yardımcı olur."
          >
            <Textarea
              id="cancel-reason"
              value={cancelReason}
              onChange={(event) => setCancelReason(event.target.value)}
              placeholder="Neden iptal etmek istiyorsunuz?"
            />
          </Field>
        </div>
      </Modal>
    </>
  )
}

function Detail({
  label,
  value,
  mono,
  wide,
}: {
  label: string
  value: string
  mono?: boolean
  wide?: boolean
}) {
  return (
    <div className={wide ? 'sm:col-span-2' : undefined}>
      <dt className="data-label">{label}</dt>
      <dd className={mono ? 'mt-1 font-mono text-sm break-all' : 'mt-1 text-sm'}>{value}</dd>
    </div>
  )
}

function describe(error: unknown): string {
  return error instanceof ApiError ? error.message : 'Bilinmeyen hata'
}
