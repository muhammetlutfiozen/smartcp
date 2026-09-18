import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Lock, Unlock, KeyRound, Plus, Trash2, Save } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { date } from '@/lib/format'
import { status } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { WhoisContacts } from '@/components/WhoisContacts'
import {
  Badge, Button, Card, CardBody, Checkbox, Field, Input, LoadingBlock,
  Select, Tabs, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

interface DomainResponse {
  domain: {
    id: number
    domain: string
    status: string
    registrar: string
    reg_date: string
    expiry_date: string
    next_due_date: string
    auto_renew: boolean
    registrar_lock: boolean
    id_protection: boolean
    nameservers: string[] | null
  }
  capabilities: string[]
}

interface DNSRecord {
  id?: string
  host: string
  type: string
  address: string
  priority?: number
  ttl?: number
}

export default function ClientDomainDetail() {
  const { id } = useParams()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [tab, setTab] = useState('general')

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'domain', id],
    queryFn: () => fetchData<DomainResponse>(`/client/domains/${id}`),
    enabled: !!id,
  })

  if (isLoading || !data) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const { domain, capabilities } = data
  const info = status('domain', domain.status)
  const can = (capability: string) => (capabilities ?? []).includes(capability)

  const tabs = [
    { id: 'general', label: t('Genel') },
    ...(can('nameservers') ? [{ id: 'ns', label: t('İsim sunucuları') }] : []),
    ...(can('dns') ? [{ id: 'dns', label: t('DNS kayıtları') }] : []),
    ...(can('contacts') ? [{ id: 'contact', label: t('WHOIS iletişim') }] : []),
    ...(can('email_forwarding') ? [{ id: 'email', label: t('E-posta yönlendirme') }] : []),
    ...(can('child_nameservers') ? [{ id: 'child-ns', label: t('Özel isim sunucuları') }] : []),
  ]

  return (
    <>
      <PageHeader
        title={domain.domain}
        breadcrumb={
          <Link to="/panel/domains" className="hover:underline">
            {t('← Alan Adlarım')}</Link>
        }
        actions={
          <Badge tone={info.tone} dot>
            {info.label}
          </Badge>
        }
      />

      <Card>
        <Tabs tabs={tabs} active={tab} onChange={setTab} />

        {tab === 'general' && (
          <CardBody className="space-y-6">
            <dl className="grid gap-x-6 gap-y-4 sm:grid-cols-2">
              <Detail label={t('Kayıt tarihi')} value={date(domain.reg_date)} />
              <Detail label={t('Bitiş tarihi')} value={date(domain.expiry_date)} />
              <Detail label={t('Sonraki ödeme')} value={date(domain.next_due_date)} />
              <Detail label={t('Kayıt firması')} value={domain.registrar || '—'} />
            </dl>

            <div className="space-y-3 border-t border-[var(--border)] pt-5">
              <AutoRenewToggle domainId={domain.id} enabled={domain.auto_renew} />
              {can('registrar_lock') && (
                <LockToggle domainId={domain.id} locked={domain.registrar_lock} />
              )}
              {can('epp') && <EPPCode domainId={domain.id} />}
            </div>
          </CardBody>
        )}

        {tab === 'ns' && <NameserverPanel domainId={domain.id} initial={domain.nameservers ?? []} />}
        {tab === 'dns' && <DNSPanel domainId={domain.id} />}
        {tab === 'contact' && (
          <CardBody>
            <WhoisContacts domainID={String(domain.id)} />
          </CardBody>
        )}
        {tab === 'email' && <EmailForwardPanel domainId={domain.id} domainName={domain.domain} />}
        {tab === 'child-ns' && <ChildNameserverPanel domainId={domain.id} domainName={domain.domain} />}
      </Card>
    </>
  )

  function AutoRenewToggle({ domainId, enabled }: { domainId: number; enabled: boolean }) {
    const mutation = useMutation({
      mutationFn: (value: boolean) =>
        api.post(`/client/domains/${domainId}/auto-renew`, { auto_renew: value }),
      onSuccess: () => {
        toast.success(t('Otomatik yenileme güncellendi'))
        void queryClient.invalidateQueries({ queryKey: ['client', 'domain', id] })
      },
      onError: (error) => toast.error(t('Güncellenemedi'), describe(error)),
    })

    return (
      <div className="flex items-center justify-between gap-4 rounded-lg border border-[var(--border)] p-3">
        <div>
          <p className="text-sm font-medium">{t('Otomatik yenileme')}</p>
          <p className="muted-text text-xs">
            {t('Kapatırsanız alan adı süresi dolduğunda yenilenmez.')}</p>
        </div>
        <Checkbox
          label=""
          checked={enabled}
          disabled={mutation.isPending}
          onChange={(event) => mutation.mutate(event.target.checked)}
        />
      </div>
    )
  }

  function LockToggle({ domainId, locked }: { domainId: number; locked: boolean }) {
    const mutation = useMutation({
      mutationFn: (value: boolean) =>
        api.post(`/client/domains/${domainId}/lock`, { locked: value }),
      onSuccess: () => {
        toast.success(t('Kayıt kilidi güncellendi'))
        void queryClient.invalidateQueries({ queryKey: ['client', 'domain', id] })
      },
      onError: (error) => toast.error(t('Güncellenemedi'), describe(error)),
    })

    return (
      <div className="flex items-center justify-between gap-4 rounded-lg border border-[var(--border)] p-3">
        <div>
          <p className="text-sm font-medium">{t('Transfer kilidi')}</p>
          <p className="muted-text text-xs">
            {t('Açıkken alan adınız izinsiz başka firmaya taşınamaz.')}</p>
        </div>
        <Button
          variant="outline"
          size="sm"
          loading={mutation.isPending}
          onClick={() => mutation.mutate(!locked)}
        >
          {locked ? <Lock className="size-4" /> : <Unlock className="size-4" />}
          {locked ? t('Kilitli') : t('Açık')}
        </Button>
      </div>
    )
  }

  function EPPCode({ domainId }: { domainId: number }) {
    const [code, setCode] = useState('')
    const mutation = useMutation({
      mutationFn: () => api.post<{ epp_code: string }>(`/client/domains/${domainId}/epp`),
      onSuccess: ({ data: result }) => setCode(result.epp_code),
      onError: (error) => toast.error(t('EPP kodu alınamadı'), describe(error)),
    })

    return (
      <div className="flex flex-wrap items-center justify-between gap-4 rounded-lg border border-[var(--border)] p-3">
        <div className="min-w-0">
          <p className="text-sm font-medium">{t('Transfer (EPP) kodu')}</p>
          {code ? (
            <code className="mt-1 block font-mono text-sm break-all text-[var(--primary)]">
              {code}
            </code>
          ) : (
            <p className="muted-text text-xs">
              {t('Alan adını başka bir firmaya taşımak için gereklidir.')}</p>
          )}
        </div>
        <Button variant="outline" size="sm" loading={mutation.isPending} onClick={() => mutation.mutate()}>
          <KeyRound className="size-4" />
          {t('Kodu göster')}</Button>
      </div>
    )
  }
}

function NameserverPanel({ domainId, initial }: { domainId: number; initial: string[] }) {
  const toast = useToast()
  const [servers, setServers] = useState<string[]>(() => {
    const padded = [...initial]
    while (padded.length < 4) padded.push('')
    return padded
  })

  const { data } = useQuery({
    queryKey: ['client', 'domain', domainId, 'ns'],
    queryFn: () => fetchData<{ nameservers: string[] }>(`/client/domains/${domainId}/nameservers`),
  })

  useEffect(() => {
    if (!data?.nameservers) return
    const padded = [...data.nameservers]
    while (padded.length < 4) padded.push('')
    setServers(padded)
  }, [data])

  const save = useMutation({
    mutationFn: () =>
      api.put(`/client/domains/${domainId}/nameservers`, {
        nameservers: servers.map((value) => value.trim()).filter(Boolean),
      }),
    onSuccess: () => toast.success(t('İsim sunucuları güncellendi')),
    onError: (error) => toast.error(t('Güncellenemedi'), describe(error)),
  })

  return (
    <CardBody className="space-y-4">
      <p className="muted-text text-sm">
        {t('En az iki isim sunucusu girmelisiniz. Değişikliğin yayılması 24 saati bulabilir.')}</p>
      <div className="grid gap-4 sm:grid-cols-2">
        {servers.map((value, index) => (
          <Field key={index} label={t('İsim sunucusu {0}', { 0: index + 1 })} htmlFor={`ns-${index}`} required={index < 2}>
            <Input
              id={`ns-${index}`}
              value={value}
              placeholder={`ns${index + 1}.ornek.com`}
              onChange={(event) =>
                setServers((current) =>
                  current.map((item, position) => (position === index ? event.target.value : item)),
                )
              }
            />
          </Field>
        ))}
      </div>
      <Button onClick={() => save.mutate()} loading={save.isPending}>
        <Save className="size-4" />
        {t('Kaydet')}</Button>
    </CardBody>
  )
}

const RECORD_TYPES = ['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'NS', 'SRV']

function DNSPanel({ domainId }: { domainId: number }) {
  const toast = useToast()
  const [records, setRecords] = useState<DNSRecord[]>([])

  const { data, isLoading } = useQuery({
    queryKey: ['client', 'domain', domainId, 'dns'],
    queryFn: () => fetchData<DNSRecord[]>(`/client/domains/${domainId}/dns`),
  })

  useEffect(() => {
    if (data) setRecords(data)
  }, [data])

  const save = useMutation({
    mutationFn: () => api.put(`/client/domains/${domainId}/dns`, { records }),
    onSuccess: () => toast.success(t('DNS kayıtları güncellendi')),
    onError: (error) => toast.error(t('Kaydedilemedi'), describe(error)),
  })

  const update = (index: number, patch: Partial<DNSRecord>) =>
    setRecords((current) =>
      current.map((record, position) => (position === index ? { ...record, ...patch } : record)),
    )

  if (isLoading) return <LoadingBlock rows={5} />

  return (
    <CardBody className="space-y-4">
      <div className="overflow-x-auto">
        <table className="w-full min-w-max text-sm">
          <thead>
            <tr>
              <th className="data-label px-2 pb-2 text-left">{t('Ad')}</th>
              <th className="data-label px-2 pb-2 text-left">{t('Tür')}</th>
              <th className="data-label px-2 pb-2 text-left">{t('Değer')}</th>
              <th className="data-label px-2 pb-2 text-left">{t('Öncelik')}</th>
              <th className="px-2 pb-2" />
            </tr>
          </thead>
          <tbody>
            {records.map((record, index) => (
              <tr key={index}>
                <td className="px-2 py-1">
                  <Input
                    aria-label={t('Kayıt {0} adı', { 0: index + 1 })}
                    value={record.host}
                    onChange={(event) => update(index, { host: event.target.value })}
                    className="h-9 w-40"
                  />
                </td>
                <td className="px-2 py-1">
                  <Select
                    aria-label={t('Kayıt {0} türü', { 0: index + 1 })}
                    value={record.type}
                    onChange={(event) => update(index, { type: event.target.value })}
                    className="h-9 w-28"
                  >
                    {RECORD_TYPES.map((type) => (
                      <option key={type} value={type}>
                        {type}
                      </option>
                    ))}
                  </Select>
                </td>
                <td className="px-2 py-1">
                  <Input
                    aria-label={t('Kayıt {0} değeri', { 0: index + 1 })}
                    value={record.address}
                    onChange={(event) => update(index, { address: event.target.value })}
                    className="h-9 w-72"
                  />
                </td>
                <td className="px-2 py-1">
                  <Input
                    aria-label={t('Kayıt {0} önceliği', { 0: index + 1 })}
                    type="number"
                    value={record.priority ?? 0}
                    onChange={(event) => update(index, { priority: Number(event.target.value) })}
                    className="h-9 w-24"
                    disabled={record.type !== 'MX' && record.type !== 'SRV'}
                  />
                </td>
                <td className="px-2 py-1">
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={t('Kayıt {0} sil', { 0: index + 1 })}
                    onClick={() => setRecords((current) => current.filter((_, p) => p !== index))}
                  >
                    <Trash2 className="size-4 text-[var(--danger)]" />
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          onClick={() =>
            setRecords((current) => [...current, { host: '@', type: 'A', address: '', ttl: 3600 }])
          }
        >
          <Plus className="size-4" />
          {t('Kayıt ekle')}</Button>
        <Button onClick={() => save.mutate()} loading={save.isPending}>
          <Save className="size-4" />
          {t('Değişiklikleri kaydet')}</Button>
      </div>
    </CardBody>
  )
}

function Detail({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="data-label">{label}</dt>
      <dd className="mt-1 text-sm">{value}</dd>
    </div>
  )
}

function describe(error: unknown): string {
  return error instanceof ApiError ? error.message : 'Bilinmeyen hata'
}

/* ------------------------------------------------------- E-posta yönlendirme */

interface MailForward {
  prefix: string
  forward_to: string
}

/** EmailForwardPanel edits the registrar-side mailbox forwards: bilgi@alan.com
 *  → kisi@gmail.com, the way WHMCS's Email Forwarding tab does. */
function EmailForwardPanel({ domainId, domainName }: { domainId: number; domainName: string }) {
  const toast = useToast()
  const [forwards, setForwards] = useState<MailForward[]>([])

  const { data, isLoading, error } = useQuery({
    queryKey: ['client', 'domain', domainId, 'email-forwards'],
    queryFn: () => fetchData<MailForward[]>(`/client/domains/${domainId}/email-forwards`),
  })

  useEffect(() => {
    if (data) setForwards(data)
  }, [data])

  const save = useMutation({
    mutationFn: () => api.put(`/client/domains/${domainId}/email-forwards`, { forwards }),
    onSuccess: () => toast.success(t('Yönlendirmeler güncellendi')),
    onError: (err) => toast.error(t('Kaydedilemedi'), describe(err)),
  })

  if (isLoading) return <LoadingBlock rows={3} />
  if (error) {
    return (
      <CardBody>
        <p className="muted-text text-sm">{describe(error)}</p>
      </CardBody>
    )
  }

  return (
    <CardBody className="space-y-4">
      <p className="muted-text text-sm">
        {t('Alan adınıza gelen e-postaları başka bir adrese yönlendirin. Ön ek kısmına yalnızca @ işaretinden önceki bölümü yazın.')}</p>

      {forwards.length === 0 && <p className="muted-text text-sm">{t('Henüz yönlendirme yok.')}</p>}

      <div className="space-y-2">
        {forwards.map((forward, index) => (
          <div key={index} className="flex flex-wrap items-center gap-2">
            <Input
              className="w-36"
              placeholder="bilgi"
              value={forward.prefix}
              onChange={(event) =>
                setForwards((current) =>
                  current.map((item, position) =>
                    position === index ? { ...item, prefix: event.target.value } : item,
                  ),
                )
              }
            />
            <span className="muted-text text-sm">@{domainName} →</span>
            <Input
              className="min-w-56 flex-1"
              type="email"
              placeholder={t('kisi@ornek.com')}
              value={forward.forward_to}
              onChange={(event) =>
                setForwards((current) =>
                  current.map((item, position) =>
                    position === index ? { ...item, forward_to: event.target.value } : item,
                  ),
                )
              }
            />
            <Button
              variant="ghost"
              size="sm"
              aria-label={t('Yönlendirmeyi kaldır')}
              onClick={() => setForwards((current) => current.filter((_, position) => position !== index))}
            >
              <Trash2 className="size-4" />
            </Button>
          </div>
        ))}
      </div>

      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          onClick={() => setForwards((current) => [...current, { prefix: '', forward_to: '' }])}
        >
          <Plus className="size-4" /> {t('Yönlendirme ekle')}</Button>
        <Button loading={save.isPending} onClick={() => save.mutate()}>
          <Save className="size-4" /> {t('Kaydet')}</Button>
      </div>
    </CardBody>
  )
}

/* ------------------------------------------------------ Özel isim sunucuları */

/** ChildNameserverPanel manages glue records (ns1.alan.com → IP) so a customer
 *  can run their own nameservers on the domain. The registrar keeps the list;
 *  this screen only sends the changes. */
function ChildNameserverPanel({ domainId, domainName }: { domainId: number; domainName: string }) {
  const toast = useToast()
  const [form, setForm] = useState({ action: 'register', host: 'ns1', ip: '', new_ip: '' })

  const run = useMutation({
    mutationFn: () =>
      api.post(`/client/domains/${domainId}/child-nameservers`, {
        action: form.action,
        host: form.host,
        ip: form.ip,
        new_ip: form.new_ip,
      }),
    onSuccess: () => {
      toast.success(t('Nameserver kaydı güncellendi'))
      setForm({ action: 'register', host: 'ns1', ip: '', new_ip: '' })
    },
    onError: (err) => toast.error(t('İşlem başarısız'), describe(err)),
  })

  return (
    <CardBody className="space-y-4">
      <p className="muted-text text-sm">
        {t('Kendi isim sunucularınızı bu alan adı altında tanımlayın (ör. ns1.')}{domainName}{t('). Kayıt, kayıt firmasına iletilir; yayılması birkaç saat sürebilir.')}</p>

      <div className="grid gap-3 sm:grid-cols-2">
        <Field label={t('İşlem')}>
          <Select
            value={form.action}
            onChange={(event) => setForm({ ...form, action: event.target.value })}
          >
            <option value="register">{t('Yeni kayıt')}</option>
            <option value="modify">{t('IP değiştir')}</option>
            <option value="delete">{t('Kaydı sil')}</option>
          </Select>
        </Field>
        <Field label={t('Sunucu adı')}>
          <div className="flex items-center gap-2">
            <Input
              value={form.host}
              onChange={(event) => setForm({ ...form, host: event.target.value })}
              placeholder="ns1"
            />
            <span className="muted-text text-sm whitespace-nowrap">.{domainName}</span>
          </div>
        </Field>
        {form.action !== 'delete' && (
          <Field label={form.action === 'modify' ? t('Mevcut IP') : t('IP adresi')}>
            <Input
              value={form.ip}
              onChange={(event) => setForm({ ...form, ip: event.target.value })}
              placeholder="203.0.113.10"
            />
          </Field>
        )}
        {form.action === 'modify' && (
          <Field label={t('Yeni IP')}>
            <Input
              value={form.new_ip}
              onChange={(event) => setForm({ ...form, new_ip: event.target.value })}
              placeholder="203.0.113.11"
            />
          </Field>
        )}
      </div>

      <Button loading={run.isPending} onClick={() => run.mutate()} disabled={!form.host.trim()}>
        <Save className="size-4" />
        {form.action === 'delete' ? t('Kaydı sil') : t('Uygula')}
      </Button>
    </CardBody>
  )
}
