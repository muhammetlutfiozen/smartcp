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
    { id: 'general', label: 'Genel' },
    ...(can('nameservers') ? [{ id: 'ns', label: 'İsim sunucuları' }] : []),
    ...(can('dns') ? [{ id: 'dns', label: 'DNS kayıtları' }] : []),
    ...(can('contacts') ? [{ id: 'contact', label: 'WHOIS iletişim' }] : []),
    ...(can('email_forwarding') ? [{ id: 'email', label: 'E-posta yönlendirme' }] : []),
    ...(can('child_nameservers') ? [{ id: 'child-ns', label: 'Özel isim sunucuları' }] : []),
  ]

  return (
    <>
      <PageHeader
        title={domain.domain}
        breadcrumb={
          <Link to="/panel/domains" className="hover:underline">
            ← Alan Adlarım
          </Link>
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
              <Detail label="Kayıt tarihi" value={date(domain.reg_date)} />
              <Detail label="Bitiş tarihi" value={date(domain.expiry_date)} />
              <Detail label="Sonraki ödeme" value={date(domain.next_due_date)} />
              <Detail label="Kayıt firması" value={domain.registrar || '—'} />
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
        toast.success('Otomatik yenileme güncellendi')
        void queryClient.invalidateQueries({ queryKey: ['client', 'domain', id] })
      },
      onError: (error) => toast.error('Güncellenemedi', describe(error)),
    })

    return (
      <div className="flex items-center justify-between gap-4 rounded-lg border border-[var(--border)] p-3">
        <div>
          <p className="text-sm font-medium">Otomatik yenileme</p>
          <p className="muted-text text-xs">
            Kapatırsanız alan adı süresi dolduğunda yenilenmez.
          </p>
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
        toast.success('Kayıt kilidi güncellendi')
        void queryClient.invalidateQueries({ queryKey: ['client', 'domain', id] })
      },
      onError: (error) => toast.error('Güncellenemedi', describe(error)),
    })

    return (
      <div className="flex items-center justify-between gap-4 rounded-lg border border-[var(--border)] p-3">
        <div>
          <p className="text-sm font-medium">Transfer kilidi</p>
          <p className="muted-text text-xs">
            Açıkken alan adınız izinsiz başka firmaya taşınamaz.
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          loading={mutation.isPending}
          onClick={() => mutation.mutate(!locked)}
        >
          {locked ? <Lock className="size-4" /> : <Unlock className="size-4" />}
          {locked ? 'Kilitli' : 'Açık'}
        </Button>
      </div>
    )
  }

  function EPPCode({ domainId }: { domainId: number }) {
    const [code, setCode] = useState('')
    const mutation = useMutation({
      mutationFn: () => api.post<{ epp_code: string }>(`/client/domains/${domainId}/epp`),
      onSuccess: ({ data: result }) => setCode(result.epp_code),
      onError: (error) => toast.error('EPP kodu alınamadı', describe(error)),
    })

    return (
      <div className="flex flex-wrap items-center justify-between gap-4 rounded-lg border border-[var(--border)] p-3">
        <div className="min-w-0">
          <p className="text-sm font-medium">Transfer (EPP) kodu</p>
          {code ? (
            <code className="mt-1 block font-mono text-sm break-all text-[var(--primary)]">
              {code}
            </code>
          ) : (
            <p className="muted-text text-xs">
              Alan adını başka bir firmaya taşımak için gereklidir.
            </p>
          )}
        </div>
        <Button variant="outline" size="sm" loading={mutation.isPending} onClick={() => mutation.mutate()}>
          <KeyRound className="size-4" />
          Kodu göster
        </Button>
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
    onSuccess: () => toast.success('İsim sunucuları güncellendi'),
    onError: (error) => toast.error('Güncellenemedi', describe(error)),
  })

  return (
    <CardBody className="space-y-4">
      <p className="muted-text text-sm">
        En az iki isim sunucusu girmelisiniz. Değişikliğin yayılması 24 saati bulabilir.
      </p>
      <div className="grid gap-4 sm:grid-cols-2">
        {servers.map((value, index) => (
          <Field key={index} label={`İsim sunucusu ${index + 1}`} htmlFor={`ns-${index}`} required={index < 2}>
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
        Kaydet
      </Button>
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
    onSuccess: () => toast.success('DNS kayıtları güncellendi'),
    onError: (error) => toast.error('Kaydedilemedi', describe(error)),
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
              <th className="data-label px-2 pb-2 text-left">Ad</th>
              <th className="data-label px-2 pb-2 text-left">Tür</th>
              <th className="data-label px-2 pb-2 text-left">Değer</th>
              <th className="data-label px-2 pb-2 text-left">Öncelik</th>
              <th className="px-2 pb-2" />
            </tr>
          </thead>
          <tbody>
            {records.map((record, index) => (
              <tr key={index}>
                <td className="px-2 py-1">
                  <Input
                    aria-label={`Kayıt ${index + 1} adı`}
                    value={record.host}
                    onChange={(event) => update(index, { host: event.target.value })}
                    className="h-9 w-40"
                  />
                </td>
                <td className="px-2 py-1">
                  <Select
                    aria-label={`Kayıt ${index + 1} türü`}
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
                    aria-label={`Kayıt ${index + 1} değeri`}
                    value={record.address}
                    onChange={(event) => update(index, { address: event.target.value })}
                    className="h-9 w-72"
                  />
                </td>
                <td className="px-2 py-1">
                  <Input
                    aria-label={`Kayıt ${index + 1} önceliği`}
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
                    aria-label={`Kayıt ${index + 1} sil`}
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
          Kayıt ekle
        </Button>
        <Button onClick={() => save.mutate()} loading={save.isPending}>
          <Save className="size-4" />
          Değişiklikleri kaydet
        </Button>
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
    onSuccess: () => toast.success('Yönlendirmeler güncellendi'),
    onError: (err) => toast.error('Kaydedilemedi', describe(err)),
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
        Alan adınıza gelen e-postaları başka bir adrese yönlendirin. Ön ek kısmına yalnızca
        @ işaretinden önceki bölümü yazın.
      </p>

      {forwards.length === 0 && <p className="muted-text text-sm">Henüz yönlendirme yok.</p>}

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
              placeholder="kisi@ornek.com"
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
              aria-label="Yönlendirmeyi kaldır"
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
          <Plus className="size-4" /> Yönlendirme ekle
        </Button>
        <Button loading={save.isPending} onClick={() => save.mutate()}>
          <Save className="size-4" /> Kaydet
        </Button>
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
      toast.success('Nameserver kaydı güncellendi')
      setForm({ action: 'register', host: 'ns1', ip: '', new_ip: '' })
    },
    onError: (err) => toast.error('İşlem başarısız', describe(err)),
  })

  return (
    <CardBody className="space-y-4">
      <p className="muted-text text-sm">
        Kendi isim sunucularınızı bu alan adı altında tanımlayın (ör. ns1.{domainName}). Kayıt,
        kayıt firmasına iletilir; yayılması birkaç saat sürebilir.
      </p>

      <div className="grid gap-3 sm:grid-cols-2">
        <Field label="İşlem">
          <Select
            value={form.action}
            onChange={(event) => setForm({ ...form, action: event.target.value })}
          >
            <option value="register">Yeni kayıt</option>
            <option value="modify">IP değiştir</option>
            <option value="delete">Kaydı sil</option>
          </Select>
        </Field>
        <Field label="Sunucu adı">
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
          <Field label={form.action === 'modify' ? 'Mevcut IP' : 'IP adresi'}>
            <Input
              value={form.ip}
              onChange={(event) => setForm({ ...form, ip: event.target.value })}
              placeholder="203.0.113.10"
            />
          </Field>
        )}
        {form.action === 'modify' && (
          <Field label="Yeni IP">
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
        {form.action === 'delete' ? 'Kaydı sil' : 'Uygula'}
      </Button>
    </CardBody>
  )
}
