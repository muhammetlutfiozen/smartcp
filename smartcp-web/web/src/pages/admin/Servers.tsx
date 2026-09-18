import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Plug, HardDrive, Package, LogIn } from 'lucide-react'
import { api, fetchData, ApiError } from '@/lib/api'
import { PageHeader } from '@/layouts/Shell'
import { useTabParam } from '@/hooks/useTabParam'
import { useAuth } from '@/hooks/useAuth'
import {
  Badge, Button, Card, CardBody, Checkbox, Field, Input, LoadingBlock, Modal,
  Select, Tabs, buttonClass, useToast,
} from '@/components/ui'
import { ServerGroupsPanel } from './Groups'
import { t } from '@/i18n'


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
  const [tab, setTab] = useTabParam('servers')

  return (
    <>
      <PageHeader
        title={t('Sunucular')}
        description={t('Hizmetlerin sağlandığı sunucular, panel bağlantıları ve yük dağıtım grupları.')}
      />
      <Card className={tab === 'servers' ? 'mb-6' : undefined}>
        <Tabs
          tabs={[
            { id: 'servers', label: t('Sunucular') },
            { id: 'groups', label: t('Sunucu grupları') },
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'groups' && <ServerGroupsPanel />}
      </Card>
      {tab === 'servers' && <ServerList />}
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

  const test = useMutation({
    mutationFn: (serverId: number) =>
      api.post<{ reachable: boolean; message: string; version: string }>(
        `/admin/servers/${serverId}/test`,
      ),
    onSuccess: (result) => {
      toast.success(t('Bağlantı başarılı'), result.data.message)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'servers'] })
    },
    onError: (error) =>
      toast.error(t('Bağlantı başarısız'), error instanceof ApiError ? error.message : ''),
  })

  return (
    <>
      {can('servers.manage') && (
        <div className="mb-4 flex justify-end">
          <Button onClick={() => setEditing({ secure: true, active: true, port: 0 })}>
            <Plus className="size-4" />
            {t('Sunucu ekle')}</Button>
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
                  {server.reachable ? t('Çevrimiçi') : t('Erişilemiyor')}
                </Badge>
              </div>

              <dl className="mt-4 space-y-2 text-sm">
                <div className="flex justify-between">
                  <dt className="muted-text">{t('Modül')}</dt>
                  <dd className="font-mono text-xs">{server.module}</dd>
                </div>
                <div className="flex justify-between">
                  <dt className="muted-text">{t('Hesap')}</dt>
                  <dd className="tabular">
                    {server.active_accounts}
                    {server.max_accounts > 0 && ` / ${server.max_accounts}`}
                  </dd>
                </div>
                {server.ns1 && (
                  <div className="flex justify-between gap-2">
                    <dt className="muted-text">{t('NS')}</dt>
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
                    {t('Test et')}</Button>
                  {/* A real link: browsers never block a tab a click opens,
                      while a scripted open after the request round-trip is
                      exactly what pop-up blockers stop. */}
                  <a
                    href={`/admin/panel-login/sunucu/${server.id}`}
                    target="_blank"
                    rel="noopener"
                    className={buttonClass('outline', 'sm', 'flex-1 justify-center')}
                    title={t('Sunucunun yönetim paneline giriş')}
                  >
                    <LogIn className="size-4" />
                    {t('Panele gir')}</a>
                  <Button
                    variant="outline"
                    size="sm"
                    className="flex-1 justify-center"
                    onClick={() => setPackagesFor(server)}
                  >
                    <Package className="size-4" />
                    {t('Paketler')}</Button>
                  <Button
                    variant="outline"
                    size="sm"
                    className="flex-1 justify-center"
                    onClick={() => setEditing(server)}
                  >
                    {t('Düzenle')}</Button>
                </div>
              )}
            </Card>
          ))}

          {data?.length === 0 && (
            <Card className="md:col-span-2 xl:col-span-3">
              <CardBody className="py-12 text-center">
                <HardDrive className="muted-text mx-auto mb-3 size-8" />
                <p className="font-medium">{t('Henüz sunucu tanımlanmamış')}</p>
                <p className="muted-text mt-1 text-sm">
                  {t('Otomatik sağlama için en az bir sunucu eklemeniz gerekir.')}</p>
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
      description={t('Uzak paneldeki paket adları; ürün modül ayarlarında bu adı kullanın.')}
    >
      {isLoading ? (
        <LoadingBlock rows={3} />
      ) : error ? (
        <p className="text-sm text-[var(--danger)]">
          {error instanceof ApiError ? error.message : t('Paketler alınamadı.')}
        </p>
      ) : (data ?? []).length === 0 ? (
        <p className="muted-text text-sm">
          {t('Bu modül paket listelemeyi desteklemiyor veya tanımlı paket yok.')}</p>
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
      toast.success(t('Sunucu kaydedildi'))
      onSaved()
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  if (!server) return null

  const set = (key: keyof ServerRow) => (event: { target: { value: string } }) =>
    setForm((current) => ({ ...current, [key]: event.target.value }))

  return (
    <Modal
      open={!!server}
      onClose={onClose}
      title={server.id ? t('Sunucuyu düzenle') : t('Yeni sunucu')}
      description={t('Panel API bilgileri şifrelenerek saklanır.')}
      size="lg"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            {t('Vazgeç')}</Button>
          <Button onClick={() => save.mutate()} loading={save.isPending}>
            {t('Kaydet')}</Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t('Sunucu adı')} htmlFor="srv-name" required>
            <Input id="srv-name" value={form.name ?? ''} onChange={set('name')} />
          </Field>
          <Field label={t('Modül')} htmlFor="srv-module" required>
            <Select id="srv-module" value={form.module ?? ''} onChange={set('module')}>
              <option value="">{t('Seçiniz…')}</option>
              {modules.map((module) => (
                <option key={module.name} value={module.name}>
                  {module.display_name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t('Hostname')} htmlFor="srv-host">
            <Input id="srv-host" value={form.hostname ?? ''} onChange={set('hostname')} placeholder="sunucu.ornek.com" />
          </Field>
          <Field label={t('IP adresi')} htmlFor="srv-ip">
            <Input id="srv-ip" value={form.ip_address ?? ''} onChange={set('ip_address')} />
          </Field>
          <Field label={t('Kullanıcı adı')} htmlFor="srv-user">
            <Input id="srv-user" autoComplete="off" value={form.username ?? ''} onChange={set('username')} />
          </Field>
          <Field label={t('Port')} htmlFor="srv-port" hint={t('0 = modülün varsayılanı')}>
            <Input
              id="srv-port"
              type="number"
              value={form.port ?? 0}
              onChange={(event) => setForm({ ...form, port: Number(event.target.value) })}
            />
          </Field>
        </div>

        <Field
          label={t('Şifre')}
          htmlFor="srv-pass"
          hint={server.id ? t('Boş bırakırsanız mevcut şifre korunur.') : undefined}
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
          label={t('API anahtarı / token')}
          htmlFor="srv-hash"
          hint={t('cPanel API token, Proxmox API token veya Virtualizor apipass.')}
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
          <Field label={t('İsim sunucusu 1')} htmlFor="srv-ns1">
            <Input id="srv-ns1" value={form.ns1 ?? ''} onChange={set('ns1')} />
          </Field>
          <Field label={t('İsim sunucusu 2')} htmlFor="srv-ns2">
            <Input id="srv-ns2" value={form.ns2 ?? ''} onChange={set('ns2')} />
          </Field>
          <Field label={t('Azami hesap')} htmlFor="srv-max" hint={t('0 = sınırsız')}>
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
            label={t('SSL kullan (HTTPS)')}
            checked={form.secure ?? true}
            onChange={(event) => setForm({ ...form, secure: event.target.checked })}
          />
          <Checkbox
            label={t('Sunucu aktif')}
            description={t('Kapalıyken yeni hesap açılmaz.')}
            checked={form.active ?? true}
            onChange={(event) => setForm({ ...form, active: event.target.checked })}
          />
        </div>
      </div>
    </Modal>
  )
}

export { Package }
