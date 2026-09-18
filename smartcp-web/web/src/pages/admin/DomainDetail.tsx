import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { KeyRound, Lock, RefreshCw, RotateCw, Save, Unlock, Upload } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  Checkbox,
  Field,
  Input,
  LoadingBlock,
  Select,
  Textarea,
  useToast,
} from '@/components/ui'
import { ApiError, api, fetchData } from '@/lib/api'
import { useAuth } from '@/hooks/useAuth'
import { date, dateTime, money } from '@/lib/format'
import { status } from '@/lib/status'

interface Domain {
  id: number
  client_id: number
  domain: string
  tld: string
  type: string
  status: string
  registrar: string
  registration_period: number
  billing_cycle: string
  recurring_amount: string
  currency: string
  reg_date: string | null
  expiry_date: string | null
  next_due_date: string | null
  auto_renew: boolean
  id_protection: boolean
  dns_management: boolean
  registrar_lock: boolean
  do_not_renew: boolean
  nameservers: string[] | null
  notes: string
  last_sync_at: string | null
  sync_error: string
}

interface DomainResponse {
  domain: Domain
  capabilities: string[]
}

export default function AdminDomainDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const [form, setForm] = useState<Domain | null>(null)
  const [renewYears, setRenewYears] = useState(1)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'domain', id],
    queryFn: () => fetchData<DomainResponse>(`/admin/domains/${id}`),
    enabled: !!id,
  })

  useEffect(() => {
    if (data?.domain) setForm(data.domain)
  }, [data])

  const invalidate = () =>
    queryClient.invalidateQueries({ queryKey: ['admin', 'domain', id] })

  const save = useMutation({
    mutationFn: () =>
      api.post('/admin/domains', {
        ...form,
        nameservers: (form?.nameservers ?? []).filter(Boolean),
      }),
    onSuccess: () => {
      toast.success('Alan adı güncellendi')
      void invalidate()
    },
    onError: (error) =>
      toast.error('Kaydedilemedi', error instanceof ApiError ? error.message : ''),
  })

  const act = useMutation({
    mutationFn: (action: string) =>
      api.post<{ message?: string; epp_code?: string }>(`/admin/domains/${id}/action`, {
        action,
        years: renewYears,
      }),
    onSuccess: ({ data: result }, action) => {
      if (action === 'epp' && result?.epp_code) {
        toast.success('EPP kodu alındı', result.epp_code)
      } else {
        toast.success('İşlem tamamlandı', result?.message)
      }
      void invalidate()
    },
    onError: (error) =>
      toast.error('İşlem başarısız', error instanceof ApiError ? error.message : ''),
  })

  if (isLoading || !data || !form) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const info = status('domain', form.status)
  const can_ = (capability: string) => (data.capabilities ?? []).includes(capability)
  const manage = can('domains.register')

  const setNameserver = (index: number, value: string) => {
    const list = [...(form.nameservers ?? [])]
    while (list.length < 4) list.push('')
    list[index] = value
    setForm({ ...form, nameservers: list })
  }

  return (
    <>
      <PageHeader
        title={form.domain}
        description={
          <Link to={`/admin/musteriler/${form.client_id}`} className="hover:underline">
            Müşteri #{form.client_id}
          </Link>
        }
        breadcrumb={
          <Link to="/admin/alan-adlari" className="hover:underline">
            ← Alan Adları
          </Link>
        }
        actions={<Badge tone={info.tone}>{info.label}</Badge>}
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Card>
            <CardHeader title="Kayıt bilgileri" />
            <CardBody>
              <dl className="grid gap-4 sm:grid-cols-3">
                <Detail label="Kayıt firması" value={form.registrar || 'Elle yönetiliyor'} />
                <Detail label="Tür" value={form.type === 'transfer' ? 'Transfer' : 'Kayıt'} />
                <Detail label="Süre" value={`${form.registration_period} yıl`} />
                <Detail label="Kayıt tarihi" value={date(form.reg_date)} />
                <Detail label="Bitiş tarihi" value={date(form.expiry_date)} />
                <Detail label="Sonraki ödeme" value={date(form.next_due_date)} />
                <Detail
                  label="Yenileme ücreti"
                  value={money(form.recurring_amount, form.currency)}
                />
                <Detail label="Son senkronizasyon" value={dateTime(form.last_sync_at)} />
              </dl>

              {form.sync_error && (
                <p className="mt-4 rounded-lg bg-[var(--danger-bg)] p-3 text-sm text-[var(--danger)]">
                  Senkronizasyon hatası: {form.sync_error}
                </p>
              )}
            </CardBody>
          </Card>

          <Card>
            <CardHeader
              title="İsim sunucuları"
              description="Kayıt firmasına gönderilecek NS kayıtları."
            />
            <CardBody className="grid gap-4 sm:grid-cols-2">
              {[0, 1, 2, 3].map((index) => (
                <Field key={index} label={`NS${index + 1}`} htmlFor={`ns-${index}`}>
                  <Input
                    id={`ns-${index}`}
                    className="font-mono text-sm"
                    value={(form.nameservers ?? [])[index] ?? ''}
                    placeholder={`ns${index + 1}.ornek.com`}
                    onChange={(event) => setNameserver(index, event.target.value)}
                  />
                </Field>
              ))}
            </CardBody>
          </Card>

          <Card>
            <CardHeader title="Ayarlar" />
            <CardBody className="space-y-4">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Durum" htmlFor="dom-status">
                  <Select
                    id="dom-status"
                    value={form.status}
                    onChange={(event) => setForm({ ...form, status: event.target.value })}
                  >
                    <option value="pending">Beklemede</option>
                    <option value="pending_transfer">Transfer Sürüyor</option>
                    <option value="active">Aktif</option>
                    <option value="expired">Süresi Doldu</option>
                    <option value="cancelled">İptal</option>
                    <option value="transferred_away">Transfer Edildi</option>
                  </Select>
                </Field>
                <Field label="Yenileme ücreti" htmlFor="dom-amount">
                  <Input
                    id="dom-amount"
                    value={form.recurring_amount}
                    onChange={(event) =>
                      setForm({ ...form, recurring_amount: event.target.value })
                    }
                  />
                </Field>
              </div>

              <div className="grid gap-2 sm:grid-cols-2">
                <Checkbox
                  label="Otomatik yenile"
                  checked={form.auto_renew}
                  onChange={(event) => setForm({ ...form, auto_renew: event.target.checked })}
                />
                <Checkbox
                  label="Yenilenmeyecek"
                  description="Süre dolunca fatura kesilmez."
                  checked={form.do_not_renew}
                  onChange={(event) => setForm({ ...form, do_not_renew: event.target.checked })}
                />
                <Checkbox
                  label="Gizlilik koruması"
                  checked={form.id_protection}
                  onChange={(event) =>
                    setForm({ ...form, id_protection: event.target.checked })
                  }
                />
                <Checkbox
                  label="DNS yönetimi"
                  checked={form.dns_management}
                  onChange={(event) =>
                    setForm({ ...form, dns_management: event.target.checked })
                  }
                />
              </div>

              <Field label="Dahili not" htmlFor="dom-notes">
                <Textarea
                  id="dom-notes"
                  rows={3}
                  value={form.notes}
                  onChange={(event) => setForm({ ...form, notes: event.target.value })}
                />
              </Field>

              <Button onClick={() => save.mutate()} loading={save.isPending}>
                <Save className="size-4" /> Kaydet
              </Button>
            </CardBody>
          </Card>
        </div>

        <Card className="h-fit">
          <CardHeader
            title="Kayıt firması işlemleri"
            description={
              form.registrar
                ? `${form.registrar} modülü üzerinden çalışır.`
                : 'Bu alan adına bağlı kayıt firması yok.'
            }
          />
          <CardBody className="space-y-2">
            {!manage && <p className="muted-text text-sm">Bu işlemler için yetkiniz yok.</p>}

            {manage && form.registrar && (
              <>
                {form.status === 'pending' && can_('register') && (
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    loading={act.isPending}
                    onClick={() => act.mutate('register')}
                  >
                    <Upload className="size-4" /> Kaydı gerçekleştir
                  </Button>
                )}
                {form.status === 'pending_transfer' && can_('transfer') && (
                  <Button
                    variant="outline"
                    className="w-full justify-start"
                    loading={act.isPending}
                    onClick={() => act.mutate('transfer')}
                  >
                    <Upload className="size-4" /> Transferi başlat
                  </Button>
                )}

                <div className="flex gap-2">
                  <div className="w-20">
                    <label htmlFor="renew-years" className="sr-only">
                      Yenileme süresi (yıl)
                    </label>
                    <Select
                      id="renew-years"
                      value={String(renewYears)}
                      onChange={(event) => setRenewYears(Number(event.target.value))}
                    >
                      {[1, 2, 3, 5, 10].map((year) => (
                        <option key={year} value={year}>
                          {year} yıl
                        </option>
                      ))}
                    </Select>
                  </div>
                  <Button
                    variant="outline"
                    className="flex-1 justify-start"
                    loading={act.isPending}
                    onClick={() => act.mutate('renew')}
                  >
                    <RotateCw className="size-4" /> Yenile
                  </Button>
                </div>

                <Button
                  variant="outline"
                  className="w-full justify-start"
                  loading={act.isPending}
                  onClick={() => act.mutate('sync')}
                >
                  <RefreshCw className="size-4" /> Firmadan senkronize et
                </Button>

                <Button
                  variant="outline"
                  className="w-full justify-start"
                  loading={act.isPending}
                  onClick={() => act.mutate(form.registrar_lock ? 'unlock' : 'lock')}
                >
                  {form.registrar_lock ? (
                    <>
                      <Unlock className="size-4" /> Transfer kilidini aç
                    </>
                  ) : (
                    <>
                      <Lock className="size-4" /> Transfer kilidini kapat
                    </>
                  )}
                </Button>

                <Button
                  variant="outline"
                  className="w-full justify-start"
                  loading={act.isPending}
                  onClick={() => act.mutate('epp')}
                >
                  <KeyRound className="size-4" /> EPP kodunu al
                </Button>
              </>
            )}
          </CardBody>
        </Card>
      </div>
    </>
  )
}

function Detail({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="data-label">{label}</dt>
      <dd className="mt-0.5 text-sm">{value}</dd>
    </div>
  )
}
