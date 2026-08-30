import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Inbox, Plus, Trash2 } from 'lucide-react'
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
  Textarea,
} from '@/components/ui'
import { useCollection } from '@/hooks/useCollection'
import { fetchData } from '@/lib/api'

interface Department {
  id: number
  name: string
  description: string
  email: string
  hidden: boolean
  clients_only: boolean
  pipe_replies: boolean
  no_auto_responder: boolean
  feedback_request: boolean
  sort_order: number
  imap_host: string
  imap_port: number
  imap_user: string
  imap_ssl: boolean
  auto_close_days: number
}

/** DepartmentsPanel manages the support queues, including the IMAP mailbox each
 *  one polls when e-mail piping is on. */
export function DepartmentsPanel() {
  const { rows, loading, save, remove } = useCollection<Department>(
    'ticket-departments',
    '/admin/ticket-departments',
  )
  const [editing, setEditing] = useState<
    (Partial<Department> & { imap_password?: string }) | null
  >(null)

  if (loading) return <LoadingBlock />

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">Destek departmanları</h3>
            <p className="muted-text text-sm">
              Talep kuyrukları, otomatik kapatma süreleri ve e-posta aktarımı.
            </p>
          </div>
          <Button
            size="sm"
            onClick={() =>
              setEditing({
                name: '',
                description: '',
                email: '',
                imap_port: 993,
                imap_ssl: true,
                auto_close_days: 0,
              })
            }
          >
            <Plus className="size-4" /> Departman ekle
          </Button>
        </div>

        {rows.length === 0 ? (
          <EmptyState
            icon={<Inbox className="size-6" />}
            title="Departman yok"
            description="Müşterilerin talep açabilmesi için en az bir departman gerekir."
          />
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {rows.map((department) => (
              <li key={department.id} className="flex flex-wrap items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{department.name}</p>
                  <p className="muted-text text-sm">
                    {department.email || 'E-posta tanımsız'}
                    {department.auto_close_days > 0 &&
                      ` · ${department.auto_close_days} gün sonra otomatik kapanır`}
                  </p>
                </div>
                {department.hidden && <Badge tone="neutral">Gizli</Badge>}
                {department.pipe_replies && <Badge tone="info">E-posta aktarımı</Badge>}
                <Button variant="ghost" size="sm" onClick={() => setEditing({ ...department })}>
                  Düzenle
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(department.id)}
                  aria-label={`${department.name} departmanını sil`}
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
        title={editing?.id ? 'Departmanı düzenle' : 'Yeni departman'}
        size="lg"
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              Vazgeç
            </Button>
            <Button
              loading={save.isPending}
              onClick={() =>
                editing && save.mutate(editing, { onSuccess: () => setEditing(null) })
              }
            >
              Kaydet
            </Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Departman adı" htmlFor="dp-name" required>
                <Input
                  id="dp-name"
                  value={editing.name ?? ''}
                  onChange={(event) => setEditing({ ...editing, name: event.target.value })}
                />
              </Field>
              <Field label="E-posta adresi" htmlFor="dp-mail">
                <Input
                  id="dp-mail"
                  type="email"
                  value={editing.email ?? ''}
                  onChange={(event) => setEditing({ ...editing, email: event.target.value })}
                />
              </Field>
            </div>
            <Field label="Açıklama" htmlFor="dp-desc">
              <Textarea
                id="dp-desc"
                rows={2}
                value={editing.description ?? ''}
                onChange={(event) => setEditing({ ...editing, description: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field
                label="Otomatik kapatma (gün)"
                htmlFor="dp-close"
                hint="0 = otomatik kapatma yok"
              >
                <Input
                  id="dp-close"
                  type="number"
                  value={editing.auto_close_days ?? 0}
                  onChange={(event) =>
                    setEditing({ ...editing, auto_close_days: Number(event.target.value) })
                  }
                />
              </Field>
              <Field label="Sıra" htmlFor="dp-sort">
                <Input
                  id="dp-sort"
                  type="number"
                  value={editing.sort_order ?? 0}
                  onChange={(event) =>
                    setEditing({ ...editing, sort_order: Number(event.target.value) })
                  }
                />
              </Field>
            </div>

            <div className="grid gap-2 sm:grid-cols-2">
              <Checkbox
                label="Müşteri panelinde gizle"
                checked={editing.hidden ?? false}
                onChange={(event) => setEditing({ ...editing, hidden: event.target.checked })}
              />
              <Checkbox
                label="Yalnızca kayıtlı müşteriler"
                checked={editing.clients_only ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, clients_only: event.target.checked })
                }
              />
              <Checkbox
                label="Otomatik yanıt gönderme"
                checked={editing.no_auto_responder ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, no_auto_responder: event.target.checked })
                }
              />
              <Checkbox
                label="Kapanışta memnuniyet anketi gönder"
                checked={editing.feedback_request ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, feedback_request: event.target.checked })
                }
              />
            </div>

            <fieldset className="space-y-3 border-t border-[var(--border)] pt-4">
              <legend className="data-label">E-posta aktarımı (IMAP)</legend>
              <Checkbox
                label="Gelen e-postaları talebe çevir"
                checked={editing.pipe_replies ?? false}
                onChange={(event) =>
                  setEditing({ ...editing, pipe_replies: event.target.checked })
                }
              />
              {editing.pipe_replies && (
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field label="IMAP sunucusu" htmlFor="dp-imap-host">
                    <Input
                      id="dp-imap-host"
                      value={editing.imap_host ?? ''}
                      onChange={(event) =>
                        setEditing({ ...editing, imap_host: event.target.value })
                      }
                    />
                  </Field>
                  <Field label="Port" htmlFor="dp-imap-port">
                    <Input
                      id="dp-imap-port"
                      type="number"
                      value={editing.imap_port ?? 993}
                      onChange={(event) =>
                        setEditing({ ...editing, imap_port: Number(event.target.value) })
                      }
                    />
                  </Field>
                  <Field label="Kullanıcı adı" htmlFor="dp-imap-user">
                    <Input
                      id="dp-imap-user"
                      value={editing.imap_user ?? ''}
                      onChange={(event) =>
                        setEditing({ ...editing, imap_user: event.target.value })
                      }
                    />
                  </Field>
                  <Field
                    label="Şifre"
                    htmlFor="dp-imap-pass"
                    hint="Boş bırakılırsa mevcut şifre korunur."
                  >
                    <Input
                      id="dp-imap-pass"
                      type="password"
                      value={editing.imap_password ?? ''}
                      onChange={(event) =>
                        setEditing({ ...editing, imap_password: event.target.value })
                      }
                    />
                  </Field>
                  <Checkbox
                    label="SSL/TLS kullan"
                    checked={editing.imap_ssl ?? true}
                    onChange={(event) =>
                      setEditing({ ...editing, imap_ssl: event.target.checked })
                    }
                  />
                </div>
              )}
            </fieldset>
          </div>
        )}
      </Modal>
    </>
  )
}

interface PredefinedReply {
  id: number
  category_id: number
  name: string
  reply: string
  sort_order: number
}

/** RepliesPanel manages the canned answers staff insert into ticket replies. */
export function RepliesPanel() {
  const { rows, loading, save, remove } = useCollection<PredefinedReply>(
    'predefined-replies',
    '/admin/predefined-replies',
  )
  const [editing, setEditing] = useState<Partial<PredefinedReply> | null>(null)

  if (loading) return <LoadingBlock />

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">Hazır yanıtlar</h3>
            <p className="muted-text text-sm">
              Sık verilen cevapları tek tıkla yanıt kutusuna eklemek için.
            </p>
          </div>
          <Button size="sm" onClick={() => setEditing({ name: '', reply: '', sort_order: 0 })}>
            <Plus className="size-4" /> Yanıt ekle
          </Button>
        </div>

        {rows.length === 0 ? (
          <p className="muted-text text-sm">Hazır yanıt yok.</p>
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {rows.map((reply) => (
              <li key={reply.id} className="flex flex-wrap items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{reply.name}</p>
                  <p className="muted-text line-clamp-1 text-sm">{reply.reply}</p>
                </div>
                <Button variant="ghost" size="sm" onClick={() => setEditing({ ...reply })}>
                  Düzenle
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(reply.id)}
                  aria-label={`${reply.name} yanıtını sil`}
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
        title={editing?.id ? 'Yanıtı düzenle' : 'Yeni hazır yanıt'}
        size="lg"
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              Vazgeç
            </Button>
            <Button
              loading={save.isPending}
              onClick={() =>
                editing && save.mutate(editing, { onSuccess: () => setEditing(null) })
              }
            >
              Kaydet
            </Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label="Başlık" htmlFor="pr-name" required>
              <Input
                id="pr-name"
                value={editing.name ?? ''}
                onChange={(event) => setEditing({ ...editing, name: event.target.value })}
              />
            </Field>
            <Field label="Yanıt metni" htmlFor="pr-body" required>
              <Textarea
                id="pr-body"
                rows={10}
                value={editing.reply ?? ''}
                onChange={(event) => setEditing({ ...editing, reply: event.target.value })}
              />
            </Field>
          </div>
        )}
      </Modal>
    </>
  )
}

interface EscalationRule {
  id: number
  name: string
  departments: string[] | null
  statuses: string[] | null
  priorities: string[] | null
  interval_minutes: number
  new_department_id: number
  new_status: string
  new_priority: string
  assign_to_admin_id: number
  predefined_reply_id: number
  active: boolean
}

const TICKET_STATUSES = ['open', 'answered', 'customer_reply', 'on_hold', 'in_progress']
const STATUS_LABELS: Record<string, string> = {
  open: 'Açık',
  answered: 'Yanıtlandı',
  customer_reply: 'Müşteri yanıtladı',
  on_hold: 'Beklemede',
  in_progress: 'İşlemde',
  closed: 'Kapalı',
}
const PRIORITIES = ['low', 'medium', 'high']
const PRIORITY_LABELS: Record<string, string> = {
  low: 'Düşük',
  medium: 'Orta',
  high: 'Yüksek',
}

/** EscalationPanel defines the rules that bump stale tickets automatically. */
export function EscalationPanel() {
  const { rows, loading, save, remove } = useCollection<EscalationRule>(
    'escalation-rules',
    '/admin/escalation-rules',
  )
  const [editing, setEditing] = useState<Partial<EscalationRule> | null>(null)

  const { data: departments } = useQuery({
    queryKey: ['admin', 'ticket-departments'],
    queryFn: () => fetchData<Department[]>('/admin/ticket-departments'),
  })
  const { data: staff } = useQuery({
    queryKey: ['admin', 'staff-select'],
    queryFn: () =>
      fetchData<{ id: number; first_name: string; last_name: string }[]>('/admin/staff', {
        per_page: 100,
      }),
  })

  if (loading) return <LoadingBlock />

  function toggleList(key: 'statuses' | 'priorities' | 'departments', value: string) {
    setEditing((current) => {
      if (!current) return current
      const list = current[key] ?? []
      return {
        ...current,
        [key]: list.includes(value)
          ? list.filter((item) => item !== value)
          : [...list, value],
      }
    })
  }

  return (
    <>
      <CardBody className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold">Yükseltme kuralları</h3>
            <p className="muted-text text-sm">
              Belirtilen süre boyunca hareket görmeyen talepler otomatik olarak yükseltilir.
            </p>
          </div>
          <Button
            size="sm"
            onClick={() =>
              setEditing({
                name: '',
                statuses: ['open'],
                priorities: [],
                departments: [],
                interval_minutes: 120,
                active: true,
              })
            }
          >
            <Plus className="size-4" /> Kural ekle
          </Button>
        </div>

        {rows.length === 0 ? (
          <p className="muted-text text-sm">Tanımlı yükseltme kuralı yok.</p>
        ) : (
          <ul className="divide-y divide-[var(--border)]">
            {rows.map((rule) => (
              <li key={rule.id} className="flex flex-wrap items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{rule.name}</p>
                  <p className="muted-text text-sm">
                    {rule.interval_minutes} dakika hareketsizlik →{' '}
                    {rule.new_priority
                      ? `öncelik ${PRIORITY_LABELS[rule.new_priority] ?? rule.new_priority}`
                      : 'yükselt'}
                  </p>
                </div>
                <Badge tone={rule.active ? 'success' : 'neutral'}>
                  {rule.active ? 'Etkin' : 'Kapalı'}
                </Badge>
                <Button variant="ghost" size="sm" onClick={() => setEditing({ ...rule })}>
                  Düzenle
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(rule.id)}
                  aria-label={`${rule.name} kuralını sil`}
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
        title={editing?.id ? 'Kuralı düzenle' : 'Yeni yükseltme kuralı'}
        size="lg"
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              Vazgeç
            </Button>
            <Button
              loading={save.isPending}
              onClick={() =>
                editing && save.mutate(editing, { onSuccess: () => setEditing(null) })
              }
            >
              Kaydet
            </Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Kural adı" htmlFor="er-name" required>
                <Input
                  id="er-name"
                  value={editing.name ?? ''}
                  onChange={(event) => setEditing({ ...editing, name: event.target.value })}
                />
              </Field>
              <Field label="Hareketsizlik süresi (dakika)" htmlFor="er-interval">
                <Input
                  id="er-interval"
                  type="number"
                  value={editing.interval_minutes ?? 120}
                  onChange={(event) =>
                    setEditing({ ...editing, interval_minutes: Number(event.target.value) })
                  }
                />
              </Field>
            </div>

            <fieldset>
              <legend className="data-label mb-2">Hangi durumlarda</legend>
              <div className="flex flex-wrap gap-3">
                {TICKET_STATUSES.map((value) => (
                  <Checkbox
                    key={value}
                    label={STATUS_LABELS[value] ?? value}
                    checked={(editing.statuses ?? []).includes(value)}
                    onChange={() => toggleList('statuses', value)}
                  />
                ))}
              </div>
            </fieldset>

            <fieldset>
              <legend className="data-label mb-2">Hangi önceliklerde</legend>
              <div className="flex flex-wrap gap-3">
                {PRIORITIES.map((value) => (
                  <Checkbox
                    key={value}
                    label={PRIORITY_LABELS[value] ?? value}
                    checked={(editing.priorities ?? []).includes(value)}
                    onChange={() => toggleList('priorities', value)}
                  />
                ))}
              </div>
            </fieldset>

            <fieldset>
              <legend className="data-label mb-2">Hangi departmanlarda</legend>
              <div className="flex flex-wrap gap-3">
                {(departments ?? []).map((department) => (
                  <Checkbox
                    key={department.id}
                    label={department.name}
                    checked={(editing.departments ?? []).includes(String(department.id))}
                    onChange={() => toggleList('departments', String(department.id))}
                  />
                ))}
              </div>
            </fieldset>

            <div className="grid gap-4 border-t border-[var(--border)] pt-4 sm:grid-cols-2">
              <Field label="Yeni öncelik" htmlFor="er-prio">
                <Select
                  id="er-prio"
                  value={editing.new_priority ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, new_priority: event.target.value })
                  }
                >
                  <option value="">Değiştirme</option>
                  {PRIORITIES.map((value) => (
                    <option key={value} value={value}>
                      {PRIORITY_LABELS[value]}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Yeni durum" htmlFor="er-status">
                <Select
                  id="er-status"
                  value={editing.new_status ?? ''}
                  onChange={(event) =>
                    setEditing({ ...editing, new_status: event.target.value })
                  }
                >
                  <option value="">Değiştirme</option>
                  {TICKET_STATUSES.map((value) => (
                    <option key={value} value={value}>
                      {STATUS_LABELS[value]}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Yeni departman" htmlFor="er-dept">
                <Select
                  id="er-dept"
                  value={String(editing.new_department_id ?? 0)}
                  onChange={(event) =>
                    setEditing({ ...editing, new_department_id: Number(event.target.value) })
                  }
                >
                  <option value="0">Değiştirme</option>
                  {(departments ?? []).map((department) => (
                    <option key={department.id} value={department.id}>
                      {department.name}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Ata" htmlFor="er-assign">
                <Select
                  id="er-assign"
                  value={String(editing.assign_to_admin_id ?? 0)}
                  onChange={(event) =>
                    setEditing({ ...editing, assign_to_admin_id: Number(event.target.value) })
                  }
                >
                  <option value="0">Atama yapma</option>
                  {(staff ?? []).map((member) => (
                    <option key={member.id} value={member.id}>
                      {member.first_name} {member.last_name}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>

            <Checkbox
              label="Kural etkin"
              checked={editing.active ?? true}
              onChange={(event) => setEditing({ ...editing, active: event.target.checked })}
            />
          </div>
        )}
      </Modal>
    </>
  )
}
