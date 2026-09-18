import { useState } from 'react'
import { useTabParam } from '@/hooks/useTabParam'
import { t } from '@/i18n'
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
  Tabs,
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
  new: { label: t('Yeni'), tone: 'info' },
  in_progress: { label: t('Devam ediyor'), tone: 'warning' },
  completed: { label: t('Tamamlandı'), tone: 'success' },
  postponed: { label: t('Ertelendi'), tone: 'neutral' },
}

const PRIORITIES: Record<string, { label: string; tone: Tone }> = {
  low: { label: t('Düşük'), tone: 'neutral' },
  medium: { label: t('Orta'), tone: 'info' },
  high: { label: t('Yüksek'), tone: 'danger' },
}

export default function AdminAgenda() {
  // ?tab=todos / ?tab=calendar deep-link from the sidebar; "all" keeps the
  // original side-by-side layout.
  const [tab, setTab] = useTabParam('all')
  return (
    <>
      <PageHeader
        title={t('Ajanda')}
        description={t('Kendi yapılacaklar listeniz ve ekip takvimi.')}
      />
      <Tabs
        tabs={[
          { id: 'all', label: t('Tümü') },
          { id: 'todos', label: t('Yapılacaklar') },
          { id: 'calendar', label: t('Takvim') },
        ]}
        active={tab}
        onChange={setTab}
      />
      <div className={tab === 'all' ? 'mt-4 grid gap-6 lg:grid-cols-2' : 'mt-4'}>
        {tab !== 'calendar' && <TodoList />}
        {tab !== 'todos' && <CalendarList />}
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
        title={t('Yapılacaklar')}
        description={t('Yalnızca size görünür.')}
        action={
          <Button
            size="sm"
            onClick={() =>
              setEditing({ title: '', notes: '', status: 'new', priority: 'medium', due_date: '' })
            }
          >
            <Plus className="size-4" /> {t('Ekle')}</Button>
        }
      />

      {loading ? (
        <LoadingBlock rows={4} />
      ) : rows.length === 0 ? (
        <CardBody>
          <p className="muted-text text-sm">{t('Yapılacak iş yok.')}</p>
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
                  aria-label={t('{0} durumunu değiştir', { 0: todo.title })}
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
                    {todo.due_date ? t('Son tarih {0}', { 0: date(todo.due_date) }) : t('Tarihsiz')}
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
                  {t('Düzenle')}</Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => remove.mutate(todo.id)}
                  aria-label={t('{0} işini sil', { 0: todo.title })}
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
        title={editing?.id ? t('İşi düzenle') : t('Yeni iş')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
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
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Başlık')} htmlFor="td-title" required>
              <Input
                id="td-title"
                value={editing.title ?? ''}
                onChange={(event) => setEditing({ ...editing, title: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-3">
              <Field label={t('Durum')} htmlFor="td-status">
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
              <Field label={t('Öncelik')} htmlFor="td-priority">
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
              <Field label={t('Son tarih')} htmlFor="td-due">
                <Input
                  id="td-due"
                  type="date"
                  value={editing.due_date ?? ''}
                  onChange={(event) => setEditing({ ...editing, due_date: event.target.value })}
                />
              </Field>
            </div>
            <Field label={t('Not')} htmlFor="td-notes">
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
        title={t('Takvim')}
        description={t('Bakım pencereleri, toplantılar ve hatırlatmalar.')}
        action={
          <Button
            size="sm"
            onClick={() =>
              setEditing({ title: '', description: '', start: '', end: '', colour: '#2563EB' })
            }
          >
            <Plus className="size-4" /> {t('Ekle')}</Button>
        }
      />

      {loading ? (
        <LoadingBlock rows={4} />
      ) : upcoming.length === 0 ? (
        <CardBody>
          <div className="flex items-center gap-2">
            <CalendarDays className="muted-text size-5" />
            <p className="muted-text text-sm">{t('Takvimde kayıt yok.')}</p>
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
                {t('Düzenle')}</Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => remove.mutate(event.id)}
                aria-label={t('{0} kaydını sil', { 0: event.title })}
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
        title={editing?.id ? t('Kaydı düzenle') : t('Yeni takvim kaydı')}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t('Vazgeç')}</Button>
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
              {t('Kaydet')}</Button>
          </div>
        }
      >
        {editing && (
          <div className="space-y-4">
            <Field label={t('Başlık')} htmlFor="ce-title" required>
              <Input
                id="ce-title"
                value={editing.title ?? ''}
                onChange={(event) => setEditing({ ...editing, title: event.target.value })}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('Başlangıç')} htmlFor="ce-start" required>
                <Input
                  id="ce-start"
                  type="datetime-local"
                  value={editing.start ?? ''}
                  onChange={(event) => setEditing({ ...editing, start: event.target.value })}
                />
              </Field>
              <Field label={t('Bitiş')} htmlFor="ce-end">
                <Input
                  id="ce-end"
                  type="datetime-local"
                  value={editing.end ?? ''}
                  onChange={(event) => setEditing({ ...editing, end: event.target.value })}
                />
              </Field>
              <Field label={t('Renk')} htmlFor="ce-colour">
                <Input
                  id="ce-colour"
                  type="color"
                  className="h-10 w-20 p-1"
                  value={editing.colour || '#2563EB'}
                  onChange={(event) => setEditing({ ...editing, colour: event.target.value })}
                />
              </Field>
            </div>
            <Field label={t('Açıklama')} htmlFor="ce-desc">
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
