import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Plug, HardDrive, Package, LogIn } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { useAuth } from '@/hooks/useAuth'
import {
  Badge, Button, Card, CardBody, Checkbox, Field, Input, LoadingBlock, Modal,
  Select, Tabs, useToast,
} from '@/components/ui'
import { ServerGroupsPanel } from './Groups'

/** PanelLink mirrors the API's answer: a URL, and whether it already carries a
 *  session or is just the panel's login page. */
interface PanelLink {
  url: string
  single_sign_on: boolean
  server?: string
}

interface ServerRow {
  id: number
  name: string
  hostname: string
  ip_address: string
  module: string
  username: string
  port: number
  secure: boolean
  active: boolean
  disabled: boolean
  max_accounts: number
  active_accounts: number
  reachable: boolean
  status_message: string
  ns1: string
  ns2: string
}

interface ModuleMeta {
  name: string
  display_name: string
}

export default function AdminServers() {
  const [tab, setTab] = useState('sunucular')

  return (
    <>
      <PageHeader
        title="Sunucular"
        description="Hizmetlerin sağlandığı sunucular, panel bağlantıları ve yük dağıtım grupları."
      />
      <Card className={tab === 'sunucular' ? 'mb-6' : undefined}>
        <Tabs
          tabs={[
            { id: 'sunucular', label: 'Sunucular' },
            { id: 'gruplar', label: 'Sunucu grupları' },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'gruplar' && <ServerGroupsPanel />}
      </Card>
      {tab === 'sunucular' && <ServerList />}
    </>
  )
}

function ServerList() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const [editing, setEditing] = useState<Partial<ServerRow> | null>(null)
  const [packagesFor, setPackagesFor] = useState<ServerRow | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['admin', 'servers'],
    queryFn: async () => {
      const envelope = await api.get<ServerRow[]>('/admin/servers', { per_page: 100 })
      return envelope.data
    },
  })

  const { data: modules } = useQuery({
    queryKey: ['admin', 'modules', 'server'],
    queryFn: () => fetchData<ModuleMeta[]>('/admin/modules', { kind: 'server' }),
  })

  // A panel session opens in a new tab. window.open is called before the
  // request so Safari does not treat it as a pop-up: the tab is filled in when
  // the link arrives, or closed if the server refuses.
  const login = useMutation({
    mutationFn: async (serverId: number) => {
      const tab = window.open('', '_blank', 'noopener,noreferrer')
      try {
        const result = await api.post<PanelLink>(`/admin/servers/${serverId}/login`)
        if (tab) tab.location.href = result.data.url
        else window.open(result.data.url, '_blank', 'noopener,noreferrer')
        return result.data
      } catch (error) {
        tab?.close()
        throw error
      }
    },
    onSuccess: (link) => {
      if (!link.single_sign_on) {
        toast.success(
          'Panel adresi açıldı',
          'Bu modül tek tıkla giriş desteklemiyor; açılan sayfada kendiniz giriş yapmalısınız.',
        )
      }
    },
    onError: (error) =>
      toast.error('Panele giriş yapılamadı', error instanceof ApiError ? error.message : ''),
  })

  const test = useMutation({
    mutationFn: (serverId: number) =>
      api.post<{ reachable: boolean; message: string; version: string }>(
        `/admin/servers/${serverId}/test`,
      ),
    onSuccess: (result) => {
      toast.success('Bağlantı başarılı', result.data.message)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'servers'] })
    },
    onError: (error) =>
      toast.error('Bağlantı başarısız', error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      {can('servers.manage') && (
        <div className="mb-4 flex justify-end">
          <Button onClick={() => setEditing({ secure: true, active: true, port: 0 })}>
            <Plus className="size-4" />
            Sunucu ekle
          </Button>
        </div>
      )}

      {isLoading ? (
        <Card>
          <LoadingBlock rows={4} />
        </Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {data?.map((server) => (
            <Card key={server.id} className="flex flex-col p-5">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <h3 className="truncate font-medium">{server.name}</h3>
                  <p className="muted-text truncate font-mono text-xs">
                    {server.hostname || server.ip_address}
                  </p>
                </div>
                <Badge tone={server.reachable ? 'success' : 'danger'} dot>
                  {server.reachable ? 'Çevrimiçi' : 'Erişilemiyor'}
                </Badge>
              </div>

              <dl className="mt-4 space-y-2 text-sm">
                <div className="flex justify-between">
                  <dt className="muted-text">Modül</dt>
                  <dd className="font-mono text-xs">{server.module}</dd>
                </div>
                <div className="flex justify-between">
                  <dt className="muted-text">Hesap</dt>
                  <dd className="tabular">
                    {server.active_accounts}
                    {server.max_accounts > 0 && ` / ${server.max_accounts}`}
                  </dd>
                </div>
                {server.ns1 && (
                  <div className="flex justify-between gap-2">
                    <dt className="muted-text">NS</dt>
                    <dd className="truncate text-right font-mono text-xs">{server.ns1}</dd>
                  </div>
                )}
              </dl>

              {!server.reachable && server.status_message && (
                <p className="mt-3 rounded-lg bg-[var(--danger-bg)] p-2 text-xs text-[var(--danger)]">
                  {server.status_message}
                </p>
              )}

              {can('servers.manage') && (
                <div className="mt-4 flex gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    className="flex-1 justify-center"
                    loading={test.isPending}
                    onClick={() => test.mutate(server.id)}
                  >
                    <Plug className="size-4" />
                    Test et
                  </Button>
                  <Button
                    variant="outline"
                    size="sm"
                    className="flex-1 justify-center"
                    loading={login.isPending}
                    onClick={() => login.mutate(server.id)}
                    title="Sunucunun yönetim paneline giriş"
                  >
                    <LogIn className="size-4" />
                    Panele gir
                  </Button>
                  <Button
                    variant="outline"
                    size="sm"
                    className="flex-1 justify-center"
                    onClick={() => setPackagesFor(server)}
                  >
                    <Package className="size-4" />
                    Paketler
                  </Button>
                  <Button
                    variant="outline"
                    size="sm"
                    className="flex-1 justify-center"
                    onClick={() => setEditing(server)}
                  >
                    Düzenle
                  </Button>
                </div>
              )}
            </Card>
          ))}

          {data?.length === 0 && (
            <Card className="md:col-span-2 xl:col-span-3">
              <CardBody className="py-12 text-center">
                <HardDrive className="muted-text mx-auto mb-3 size-8" />
                <p className="font-medium">Henüz sunucu tanımlanmamış</p>
                <p className="muted-text mt-1 text-sm">
                  Otomatik sağlama için en az bir sunucu eklemeniz gerekir.
                </p>
              </CardBody>
            </Card>
          )}
        </div>
      )}

      <ServerModal
        server={editing}
        modules={modules ?? []}
        onClose={() => setEditing(null)}
        onSaved={() => {
          setEditing(null)
          void queryClient.invalidateQueries({ queryKey: ['admin', 'servers'] })
        }}
      />

      <PackageList server={packagesFor} onClose={() => setPackagesFor(null)} />
    </>
  )
}

interface RemotePackage {
  id: string
  name: string
  notes?: string
}

/** PackageList reads the plans defined on the remote panel, so a product's
 *  module settings can be filled in with the exact package name. */
function PackageList({ server, onClose }: { server: ServerRow | null; onClose: () => void }) {
  const { data, isLoading, error } = useQuery({
    queryKey: ['admin', 'server-packages', server?.id],
    queryFn: () => fetchData<RemotePackage[]>(`/admin/servers/${server?.id}/packages`),
    enabled: !!server,
    retry: false,
  })

  return (
    <Modal
      open={!!server}
      onClose={onClose}
      title={server ? `${server.name} paketleri` : ''}
      description="Uzak paneldeki paket adları; ürün modül ayarlarında bu adı kullanın."
    >
      {isLoading ? (
        <LoadingBlock rows={3} />
      ) : error ? (
        <p className="text-sm text-[var(--danger)]">
          {error instanceof ApiError ? error.message : 'Paketler alınamadı.'}
        </p>
      ) : (data ?? []).length === 0 ? (
        <p className="muted-text text-sm">
          Bu modül paket listelemeyi desteklemiyor veya tanımlı paket yok.
        </p>
      ) : (
        <ul className="divide-y divide-[var(--border)]">
          {(data ?? []).map((pkg) => (
            <li key={pkg.id} className="flex items-center justify-between gap-3 py-2.5">
              <div className="min-w-0">
                <p className="font-mono text-sm">{pkg.id}</p>
                {pkg.name !== pkg.id && <p className="muted-text text-xs">{pkg.name}</p>}
              </div>
              {pkg.notes && <span className="muted-text text-xs">{pkg.notes}</span>}
            </li>
          ))}
        </ul>
      )}
    </Modal>
  )
}

function ServerModal({
  server, modules, onClose, onSaved,
}: {
  server: Partial<ServerRow> | null
  modules: ModuleMeta[]
  onClose: () => void
  onSaved: () => void
}) {
  const toast = useToast()
  const [form, setForm] = useState<Partial<ServerRow>>({})
  const [password, setPassword] = useState('')
  const [accessHash, setAccessHash] = useState('')
  const [seeded, setSeeded] = useState<number | null>(null)

  // Reset the form whenever a different server opens.
  if (server && seeded !== (server.id ?? 0)) {
    setForm(server)
    setPassword('')
    setAccessHash('')
    setSeeded(server.id ?? 0)
  }

  const save = useMutation({
    mutationFn: () =>
      api.post('/admin/servers', {
        ...form,
        password,
        access_hash_plain: accessHash,
      }),
    onSuccess: () => {
      toast.success('Sunucu kaydedildi')
      onSaved()
    },
    onError: (error) =>
      toast.error('Kaydedilemedi', error instanceof ApiError ? error.message : ''),
  })

  if (!server) return null

  const set = (key: keyof ServerRow) => (event: { target: { value: string } }) =>
    setForm((current) => ({ ...current, [key]: event.target.value }))

  return (
    <Modal
      open={!!server}
      onClose={onClose}
      title={server.id ? 'Sunucuyu düzenle' : 'Yeni sunucu'}
      description="Panel API bilgileri şifrelenerek saklanır."
      size="lg"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Vazgeç
          </Button>
          <Button onClick={() => save.mutate()} loading={save.isPending}>
            Kaydet
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Sunucu adı" htmlFor="srv-name" required>
            <Input id="srv-name" value={form.name ?? ''} onChange={set('name')} />
          </Field>
          <Field label="Modül" htmlFor="srv-module" required>
            <Select id="srv-module" value={form.module ?? ''} onChange={set('module')}>
              <option value="">Seçiniz…</option>
              {modules.map((module) => (
                <option key={module.name} value={module.name}>
                  {module.display_name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Hostname" htmlFor="srv-host">
            <Input id="srv-host" value={form.hostname ?? ''} onChange={set('hostname')} placeholder="sunucu.ornek.com" />
          </Field>
          <Field label="IP adresi" htmlFor="srv-ip">
            <Input id="srv-ip" value={form.ip_address ?? ''} onChange={set('ip_address')} />
          </Field>
          <Field label="Kullanıcı adı" htmlFor="srv-user">
            <Input id="srv-user" autoComplete="off" value={form.username ?? ''} onChange={set('username')} />
          </Field>
          <Field label="Port" htmlFor="srv-port" hint="0 = modülün varsayılanı">
            <Input
              id="srv-port"
              type="number"
              value={form.port ?? 0}
              onChange={(event) => setForm({ ...form, port: Number(event.target.value) })}
            />
          </Field>
        </div>

        <Field
          label="Şifre"
          htmlFor="srv-pass"
          hint={server.id ? 'Boş bırakırsanız mevcut şifre korunur.' : undefined}
        >
          <Input
            id="srv-pass"
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
        </Field>

        <Field
          label="API anahtarı / token"
          htmlFor="srv-hash"
          hint="cPanel API token, Proxmox API token veya Virtualizor apipass."
        >
          <Input
            id="srv-hash"
            type="password"
            autoComplete="off"
            value={accessHash}
            onChange={(event) => setAccessHash(event.target.value)}
          />
        </Field>

        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="İsim sunucusu 1" htmlFor="srv-ns1">
            <Input id="srv-ns1" value={form.ns1 ?? ''} onChange={set('ns1')} />
          </Field>
          <Field label="İsim sunucusu 2" htmlFor="srv-ns2">
            <Input id="srv-ns2" value={form.ns2 ?? ''} onChange={set('ns2')} />
          </Field>
          <Field label="Azami hesap" htmlFor="srv-max" hint="0 = sınırsız">
            <Input
              id="srv-max"
              type="number"
              value={form.max_accounts ?? 0}
              onChange={(event) => setForm({ ...form, max_accounts: Number(event.target.value) })}
            />
          </Field>
        </div>

        <div className="space-y-2">
          <Checkbox
            label="SSL kullan (HTTPS)"
            checked={form.secure ?? true}
            onChange={(event) => setForm({ ...form, secure: event.target.checked })}
          />
          <Checkbox
            label="Sunucu aktif"
            description="Kapalıyken yeni hesap açılmaz."
            checked={form.active ?? true}
            onChange={(event) => setForm({ ...form, active: event.target.checked })}
          />
        </div>
      </div>
    </Modal>
  )
}

export { Package }
