import { useState } from 'react'
import { CalendarDays, CheckCircle2, Circle, Plus, Trash2 } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  Field,
  Input,
  LoadingBlock,
  Modal,
  Select,
  Textarea,
  type Tone,
} from '@/components/ui'
import { useCollection } from '@/hooks/useCollection'
import { date, dateTime } from '@/lib/format'

interface Todo {
  id: number
  title: string
  notes: string
  status: string
  priority: string
  due_date: string | null
  date: string
}

interface CalendarEvent {
  id: number
  title: string
  description: string
  start: string
  end: string
  all_day: boolean
  colour: string
}

const TODO_STATUSES: Record<string, { label: string; tone: Tone }> = {
  new: { label: 'Yeni', tone: 'info' },
  in_progress: { label: 'Devam ediyor', tone: 'warning' },
  completed: { label: 'Tamamlandı', tone: 'success' },
  postponed: { label: 'Ertelendi', tone: 'neutral' },
}

const PRIORITIES: Record<string, { label: string; tone: Tone }> = {
  low: { label: 'Düşük', tone: 'neutral' },
  medium: { label: 'Orta', tone: 'info' },
  high: { label: 'Yüksek', tone: 'danger' },
}

export default function AdminAgenda() {
  return (
    <>
      <PageHeader
        title="Ajanda"
        description="Kendi yapılacaklar listeniz ve ekip takvimi."
      />
      <div className="grid gap-6 lg:grid-cols-2">
        <TodoList />
        <CalendarList />
      </div>
    </>
  )
}

/** TodoList is the operator's personal task list; each row toggles between the
 *  workflow states without opening the editor. */
function TodoList() {
  const { rows, loading, save, remove } = useCollection<Todo>('todos', '/admin/todos')
  const [editing, setEditing] = useState<Partial<Todo> | null>(null)

  function cycleStatus(todo: Todo) {
    const order = ['new', 'in_progress', 'completed']
    const next = order[(order.indexOf(todo.status) + 1) % order.length]
    save.mutate({ ...todo, status: next })
  }

  return (
    <Card>
      <CardHeader
        title="Yapılacaklar"
        description="Yalnızca size görünür."
        action={
          <Button
            size="sm"
            onClick={() =>
              setEditing({ title: '', notes: '', status: 'new', priority: 'medium', due_date: '' })
            }
          >
            <Plus className="size-4" /> Ekle
          </Button>
        }
      />

      {loading ? (
        <LoadingBlock rows={4} />
      ) : rows.length === 0 ? (
        <CardBody>
          <p className="muted-text text-sm">Yapılacak iş yok.</p>
        </CardBody>
      ) : (
        <ul className="divide-y divide-[var(--border)]">
          {rows.map((todo) => {
            const info = TODO_STATUSES[todo.status] ?? { label: todo.status, tone: 'neutral' }
            const priority = PRIORITIES[todo.priority] ?? { label: todo.priority, tone: 'neutral' }
            return (
              <li key={todo.id} className="flex flex-wrap items-center gap-3 px-5 py-3">
                <button
                  type="button"
                  onClick={() => cycleStatus(todo)}
                  aria-label={`${todo.title} durumunu değiştir`}
                  className="shrink-0"
                >
                  {todo.status === 'completed' ? (
                    <CheckCircle2 className="size-5 text-[var(--success)]" />
                  ) : (
                    <Circle className="muted-text size-5" />
                  )}
                </button>
                <div className="min-w-0 flex-1">
                  <p
                    className={
                      todo.status === 'completed'
                        ? 'muted-text font-medium line-through'
                        : 'font-medium'
                    }
                  >
                    {todo.title}
                  </p>
                  <p className="muted-text text-xs">
                    {todo.due_date ? `Son tarih ${date(todo.due_date)}` : 'Tarihsiz'}
                  </p>
                </div>
                <Badge tone={priority.tone}>{priority.label}</Badge>
                <Badge tone={info.tone}>{info.label}</Badge>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    setEditing({
                      ...todo,
                      due_date: todo.due_date ? todo.due_date.slice(0, 10) : '',
                    })
                  }
                >
                  Düzenle
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(todo.id)}
                  aria-label={`${todo.title} işini sil`}
                >
                  <Trash2 className="size-4" />
                </Button>
              </li>
            )
          })}
        </ul>
      )}

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? 'İşi düzenle' : 'Yeni iş'}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              Vazgeç
            </Button>
            <Button
              loading={save.isPending}
              onClick={() =>
                editing &&
                save.mutate(
                  {
                    ...editing,
                    due_date: editing.due_date ? `${editing.due_date}T00:00:00Z` : null,
                  },
                  { onSuccess: () => setEditing(null) },
                )
              }
            >
              Kaydet
            </Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label="Başlık" htmlFor="td-title" required>
              <Input
                id="td-title"
                value={editing.title ?? ''}
                onChange={(event) => setEditing({ ...editing, title: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-3">
              <Field label="Durum" htmlFor="td-status">
                <Select
                  id="td-status"
                  value={editing.status ?? 'new'}
                  onChange={(event) => setEditing({ ...editing, status: event.target.value })}
                >
                  {Object.entries(TODO_STATUSES).map(([key, info]) => (
                    <option key={key} value={key}>
                      {info.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Öncelik" htmlFor="td-priority">
                <Select
                  id="td-priority"
                  value={editing.priority ?? 'medium'}
                  onChange={(event) => setEditing({ ...editing, priority: event.target.value })}
                >
                  {Object.entries(PRIORITIES).map(([key, info]) => (
                    <option key={key} value={key}>
                      {info.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Son tarih" htmlFor="td-due">
                <Input
                  id="td-due"
                  type="date"
                  value={editing.due_date ?? ''}
                  onChange={(event) => setEditing({ ...editing, due_date: event.target.value })}
                />
              </Field>
            </div>
            <Field label="Not" htmlFor="td-notes">
              <Textarea
                id="td-notes"
                rows={3}
                value={editing.notes ?? ''}
                onChange={(event) => setEditing({ ...editing, notes: event.target.value })}
              />
            </Field>
          </div>
        )}
      </Modal>
    </Card>
  )
}

/** CalendarList shows upcoming staff events in date order. A month grid would
 *  add little here: the list is what operators scan for "what is next". */
function CalendarList() {
  const { rows, loading, save, remove } = useCollection<CalendarEvent>(
    'calendar',
    '/admin/calendar',
  )
  const [editing, setEditing] = useState<Partial<CalendarEvent> | null>(null)

  const upcoming = [...rows].sort(
    (a, b) => new Date(a.start).getTime() - new Date(b.start).getTime(),
  )

  return (
    <Card>
      <CardHeader
        title="Takvim"
        description="Bakım pencereleri, toplantılar ve hatırlatmalar."
        action={
          <Button
            size="sm"
            onClick={() =>
              setEditing({ title: '', description: '', start: '', end: '', colour: '#2563EB' })
            }
          >
            <Plus className="size-4" /> Ekle
          </Button>
        }
      />

      {loading ? (
        <LoadingBlock rows={4} />
      ) : upcoming.length === 0 ? (
        <CardBody>
          <div className="flex items-center gap-2">
            <CalendarDays className="muted-text size-5" />
            <p className="muted-text text-sm">Takvimde kayıt yok.</p>
          </div>
        </CardBody>
      ) : (
        <ul className="divide-y divide-[var(--border)]">
          {upcoming.map((event) => (
            <li key={event.id} className="flex flex-wrap items-center gap-3 px-5 py-3">
              <span
                className="h-8 w-1 shrink-0 rounded"
                style={{ backgroundColor: event.colour || '#2563EB' }}
                aria-hidden
              />
              <div className="min-w-0 flex-1">
                <p className="font-medium">{event.title}</p>
                <p className="muted-text text-xs">
                  {event.all_day ? date(event.start) : dateTime(event.start)}
                  {event.end && !event.all_day && ` – ${dateTime(event.end)}`}
                </p>
              </div>
              <Button
                variant="ghost"
                size="sm"
                onClick={() =>
                  setEditing({
                    ...event,
                    start: event.start ? event.start.slice(0, 16) : '',
                    end: event.end ? event.end.slice(0, 16) : '',
                  })
                }
              >
                Düzenle
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => remove.mutate(event.id)}
                aria-label={`${event.title} kaydını sil`}
              >
                <Trash2 className="size-4" />
              </Button>
            </li>
          ))}
        </ul>
      )}

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? 'Kaydı düzenle' : 'Yeni takvim kaydı'}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              Vazgeç
            </Button>
            <Button
              loading={save.isPending}
              onClick={() =>
                editing &&
                save.mutate(
                  {
                    ...editing,
                    start: editing.start ? `${editing.start}:00Z` : undefined,
                    end: editing.end ? `${editing.end}:00Z` : undefined,
                  },
                  { onSuccess: () => setEditing(null) },
                )
              }
            >
              Kaydet
            </Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label="Başlık" htmlFor="ce-title" required>
              <Input
                id="ce-title"
                value={editing.title ?? ''}
                onChange={(event) => setEditing({ ...editing, title: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Başlangıç" htmlFor="ce-start" required>
                <Input
                  id="ce-start"
                  type="datetime-local"
                  value={editing.start ?? ''}
                  onChange={(event) => setEditing({ ...editing, start: event.target.value })}
                />
              </Field>
              <Field label="Bitiş" htmlFor="ce-end">
                <Input
                  id="ce-end"
                  type="datetime-local"
                  value={editing.end ?? ''}
                  onChange={(event) => setEditing({ ...editing, end: event.target.value })}
                />
              </Field>
              <Field label="Renk" htmlFor="ce-colour">
                <Input
                  id="ce-colour"
                  type="color"
                  className="h-10 w-20 p-1"
                  value={editing.colour || '#2563EB'}
                  onChange={(event) => setEditing({ ...editing, colour: event.target.value })}
                />
              </Field>
            </div>
            <Field label="Açıklama" htmlFor="ce-desc">
              <Textarea
                id="ce-desc"
                rows={3}
                value={editing.description ?? ''}
                onChange={(event) => setEditing({ ...editing, description: event.target.value })}
              />
            </Field>
          </div>
        )}
      </Modal>
    </Card>
  )
}
