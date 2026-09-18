import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Plus, Server as ServerIcon, Trash2, Users } from 'lucide-react'
import {
  Badge,
  Button,
  CardBody,
  Checkbox,
  EmptyState,
  Field,
  Input,
  LoadingBlock,
  Modal,
  Select,
  useToast,
} from '@/components/ui'
import { useCollection } from '@/hooks/useCollection'
import { fetchData } from '@/lib/api'
import { percent } from '@/lib/format'
import { t } from '@/i18n'

interface ClientGroup {
  id: number
  name: string
  colour: string
  discount_percent: string
  suspended_discount: boolean
  separate_invoices: boolean
}

/** ClientGroupsPanel manages the account groups that carry a standing discount.
 *  Deleting a group moves its members out rather than removing them. */
export function ClientGroupsPanel() {
  const { rows, loading, save, remove } = useCollection<ClientGroup>(
    'client-groups',
    '/admin/client-groups',
  )
  const [editing, setEditing] = useState<Partial<ClientGroup> | null>(null)

  if (loading) return <LoadingBlock />

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">{t('Müşteri grupları')}</h3>
            <p className="muted-text text-sm">
              {t('Gruba atanan müşterilere her siparişte otomatik indirim uygulanır.')}</p>
          </div>
          <Button
            size="sm"
            onClick={() =>
              setEditing({ name: '', colour: '#2563EB', discount_percent: '0' })
            }
          >
            <Plus className="size-4" /> {t('Grup ekle')}</Button>
        </div>

        {rows.length === 0 ? (
          <EmptyState
            icon={<Users className="size-6" />}
            title={t('Müşteri grubu yok')}
            description={t('Bayi veya kurumsal müşteriler için indirim grubu tanımlayın.')}
          />
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {rows.map((group) => (
              <li key={group.id} className="flex flex-wrap items-center gap-3 py-3">
                <span
                  className="size-3 shrink-0 rounded-full"
                  style={{ backgroundColor: group.colour }}
                  aria-hidden
                />
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{group.name}</p>
                  <p className="muted-text text-sm">
                    {t('İndirim')}{' '}{percent(Number.parseFloat(group.discount_percent))}
                    {group.separate_invoices && t(' · ayrı faturalandırma')}
                  </p>
                </div>
                <Button variant="ghost" size="sm" onClick={() => setEditing({ ...group })}>
                  {t('Düzenle')}</Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(group.id)}
                  aria-label={t('{0} grubunu sil', { 0: group.name })}
                >
                  <Trash2 className="size-4" />
                </Button>
              </li>
            ))}
          </ul>
        )}
      </CardBody>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Grubu düzenle') : t('Yeni müşteri grubu')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() =>
                editing && save.mutate(editing, { onSuccess: () => setEditing(null) })
              }
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Grup adı')} htmlFor="cg-name" required>
              <Input
                id="cg-name"
                value={editing.name ?? ''}
                onChange={(event) => setEditing({ ...editing, name: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('İndirim (%)')} htmlFor="cg-discount">
                <Input
                  id="cg-discount"
                  value={editing.discount_percent ?? '0'}
                  onChange={(event) =>
                    setEditing({ ...editing, discount_percent: event.target.value })
                  }
                />
              </Field>
              <Field label={t('Renk')} htmlFor="cg-colour">
                <Input
                  id="cg-colour"
                  type="color"
                  className="h-10 w-20 p-1"
                  value={editing.colour ?? '#2563EB'}
                  onChange={(event) => setEditing({ ...editing, colour: event.target.value })}
                />
              </Field>
            </div>
            <Checkbox
              label={t('Askıdaki hizmetlere de indirim uygula')}
              checked={editing.suspended_discount ?? false}
              onChange={(event) =>
                setEditing({ ...editing, suspended_discount: event.target.checked })
              }
            />
            <Checkbox
              label={t('Her hizmet için ayrı fatura kes')}
              checked={editing.separate_invoices ?? false}
              onChange={(event) =>
                setEditing({ ...editing, separate_invoices: event.target.checked })
              }
            />
          </div>
        )}
      </Modal>
    </>
  )
}

interface ServerSummary {
  id: number
  name: string
  hostname: string
}

interface ServerGroup {
  id: number
  name: string
  fill_type: string
  servers: ServerSummary[] | null
}

const FILL_TYPES: Record<string, string> = {
  least_full: t('En boş sunucuya'),
  next_until_full: t('Sırayla, dolana kadar'),
  random: 'Rastgele',
}

/** ServerGroupsPanel manages provisioning pools and their fill strategy. */
export function ServerGroupsPanel() {
  const toast = useToast()
  const { rows, loading, save, remove } = useCollection<ServerGroup>(
    'server-groups',
    '/admin/server-groups',
  )
  const [editing, setEditing] = useState<
    (Partial<ServerGroup> & { server_ids: number[] }) | null
  >(null)

  const { data: servers } = useQuery({
    queryKey: ['admin', 'servers-select'],
    queryFn: () => fetchData<ServerSummary[]>('/admin/servers', { per_page: 100 }),
  })

  if (loading) return <LoadingBlock />

  function toggleServer(serverID: number) {
    setEditing((current) =>
      current
        ? {
            ...current,
            server_ids: current.server_ids.includes(serverID)
              ? current.server_ids.filter((id) => id !== serverID)
              : [...current.server_ids, serverID],
          }
        : current,
    )
  }

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">{t('Sunucu grupları')}</h3>
            <p className="muted-text text-sm">
              {t('Bir ürün gruba bağlandığında, yeni hesaplar seçilen stratejiye göre dağıtılır.')}</p>
          </div>
          <Button
            size="sm"
            onClick={() => setEditing({ name: '', fill_type: 'least_full', server_ids: [] })}
          >
            <Plus className="size-4" /> {t('Grup ekle')}</Button>
        </div>

        {rows.length === 0 ? (
          <EmptyState
            icon={<ServerIcon className="size-6" />}
            title={t('Sunucu grubu yok')}
            description={t('Birden çok sunucuya yük dağıtmak için grup oluşturun.')}
          />
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {rows.map((group) => (
              <li key={group.id} className="flex flex-wrap items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{group.name}</p>
                  <p className="muted-text text-sm">
                    {FILL_TYPES[group.fill_type] ?? group.fill_type} ·{' '}
                    {(group.servers ?? []).length} {t('sunucu')}</p>
                </div>
                <div className="flex flex-wrap gap-1">
                  {(group.servers ?? []).map((server) => (
                    <Badge key={server.id} tone="neutral">
                      {server.name}
                    </Badge>
                  ))}
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    setEditing({
                      ...group,
                      server_ids: (group.servers ?? []).map((server) => server.id),
                    })
                  }
                >
                  {t('Düzenle')}</Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(group.id)}
                  aria-label={t('{0} grubunu sil', { 0: group.name })}
                >
                  <Trash2 className="size-4" />
                </Button>
              </li>
            ))}
          </ul>
        )}
      </CardBody>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? t('Sunucu grubunu düzenle') : t('Yeni sunucu grubu')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
            <Button
              loading={save.isPending}
              onClick={() => {
                if (!editing?.name) {
                  toast.error(t('Grup adı zorunludur'))
                  return
                }
                save.mutate(editing as Partial<ServerGroup>, {
                  onSuccess: () => setEditing(null),
                })
              }}
            >
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Grup adı')} htmlFor="sg-name" required>
              <Input
                id="sg-name"
                value={editing.name ?? ''}
                onChange={(event) => setEditing({ ...editing, name: event.target.value })}
              />
            </Field>
            <Field label={t('Doldurma stratejisi')} htmlFor="sg-fill">
              <Select
                id="sg-fill"
                value={editing.fill_type ?? 'least_full'}
                onChange={(event) => setEditing({ ...editing, fill_type: event.target.value })}
              >
                {Object.entries(FILL_TYPES).map(([key, label]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                ))}
              </Select>
            </Field>
            <fieldset>
              <legend className="data-label mb-2">{t('Gruptaki sunucular')}</legend>
              <div className="space-y-2">
                {(servers ?? []).map((server) => (
                  <Checkbox
                    key={server.id}
                    label={server.name}
                    description={server.hostname}
                    checked={editing.server_ids.includes(server.id)}
                    onChange={() => toggleServer(server.id)}
                  />
                ))}
                {(servers ?? []).length === 0 && (
                  <p className="muted-text text-sm">{t('Önce sunucu tanımlayın.')}</p>
                )}
              </div>
            </fieldset>
          </div>
        )}
      </Modal>
    </>
  )
}
