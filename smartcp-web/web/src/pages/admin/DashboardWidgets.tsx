import { Link } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Activity, ArrowRight, CheckCircle2, Circle, ClipboardList, LogIn, ShieldCheck, Users, XCircle, Zap,
} from 'lucide-react'
import { api } from '@/lib/api'
import { t } from '@/i18n'
import { dateTime, relative } from '@/lib/format'
import { Badge, Card, CardHeader } from '@/components/ui'

export interface SupportSummary { awaiting_reply: number; assigned_to_me: number; unassigned: number; answered: number }
export interface CronRun { id: number; task: string; started_at: string; success: boolean; duration_ms: number; processed: number; error: string }
export interface AutomationSummary {
  last_run_at: string | null; last_run_ok: boolean; failed_last_24h: number
  pending_module_queue: number; failed_module_queue: number; pending_cancellations: number
  recent_runs: CronRun[]
}
export interface StaffPresence { id: number; name: string; email: string; last_seen_at: string }
export interface ClientLogin { id: number; identity: string; ip_address: string; date: string }
export interface Todo { id: number; title: string; status: string; priority: string; due_date: string | null }
export interface HealthCheck { name: string; ok: boolean; message: string }

const HEALTH_LABELS: Record<string, string> = {
  cron: 'Otomasyon', servers: 'Sunucular', module_queue: t('Modül kuyruğu'), tls: 'HTTPS',
}

function Empty({ children }: { children: React.ReactNode }) {
  return <li className="muted-text px-5 py-6 text-center text-sm">{children}</li>
}

function MoreLink({ to }: { to: string }) {
  return (
    <Link to={to} className="text-sm text-[var(--primary)] hover:underline">
      {t('Tümü')} <ArrowRight className="inline size-3" />
    </Link>
  )
}

/** SupportWidget mirrors the WHMCS "Support Tickets" tile: the queues that
 *  need a human, with a direct link into each filtered list. */
export function SupportWidget({ support }: { support: SupportSummary }) {
  const rows: [string, number, string][] = [
    [t('Yanıt bekleyen'), support.awaiting_reply, '/admin/tickets?status=open'],
    [t('Bana atanan'), support.assigned_to_me, '/admin/tickets?assigned_to=me'],
    [t('Atanmamış'), support.unassigned, '/admin/tickets?assigned_to=unassigned'],
    [t('Yanıtlanan'), support.answered, '/admin/tickets?status=answered'],
  ]
  return (
    <Card>
      <CardHeader title={t('Destek kuyruğu')} action={<MoreLink to="/admin/tickets" />} />
      <ul className="divide-y divide-[var(--border)]">
        {rows.map(([label, count, to]) => (
          <li key={to}>
            <Link to={to} className="flex items-center justify-between px-5 py-2.5 text-sm hover:bg-[var(--muted)]/50">
              <span>{label}</span>
              <Badge tone={count > 0 && to.includes('open') ? 'warning' : 'neutral'}>{count}</Badge>
            </Link>
          </li>
        ))}
      </ul>
    </Card>
  )
}

/** AutomationWidget is the WHMCS "Automation Overview": the last cron run, the
 *  pending queues, and what the operator still has to decide on. */
export function AutomationWidget({ automation }: { automation: AutomationSummary }) {
  const pending: [string, number, string][] = [
    [t('Bekleyen iptal talebi'), automation.pending_cancellations, '/admin/services?tab=cancellations'],
    [t('Bekleyen modül işlemi'), automation.pending_module_queue, '/admin/services?tab=queue'],
    [t('Hatalı modül işlemi'), automation.failed_module_queue, '/admin/services?tab=queue'],
  ]
  return (
    <Card>
      <CardHeader
        title={t('Otomasyon')}
        description={
          automation.last_run_at
            ? `${t('Son çalışma')}: ${relative(automation.last_run_at)}`
            : t('Henüz çalışmadı')
        }
        action={<MoreLink to="/admin/automation?tab=history" />}
      />
      <ul className="divide-y divide-[var(--border)]">
        {pending.map(([label, count, to]) => (
          <li key={label}>
            <Link to={to} className="flex items-center justify-between px-5 py-2.5 text-sm hover:bg-[var(--muted)]/50">
              <span>{label}</span>
              <Badge tone={count > 0 ? 'warning' : 'neutral'}>{count}</Badge>
            </Link>
          </li>
        ))}
        {automation.recent_runs.slice(0, 4).map((run) => (
          <li key={run.id} className="flex items-center gap-3 px-5 py-2 text-xs">
            {run.success
              ? <CheckCircle2 className="size-3.5 shrink-0 text-[var(--success)]" />
              : <XCircle className="size-3.5 shrink-0 text-[var(--danger)]" />}
            <span className="min-w-0 flex-1 truncate font-mono">{run.task}</span>
            <span className="muted-text tabular">{relative(run.started_at)}</span>
          </li>
        ))}
        {automation.recent_runs.length === 0 && <Empty>{t('Otomasyon kaydı yok.')}</Empty>}
      </ul>
    </Card>
  )
}

/** StaffOnlineWidget lists staff active in the last 15 minutes. */
export function StaffOnlineWidget({ staff }: { staff: StaffPresence[] }) {
  return (
    <Card>
      <CardHeader title={t('Çevrimiçi personel')} description={t('Son 15 dakikada etkin')} action={<MoreLink to="/admin/settings?tab=staff" />} />
      <ul className="divide-y divide-[var(--border)]">
        {staff.map((member) => (
          <li key={member.id} className="flex items-center gap-3 px-5 py-2.5">
            <span className="grid size-8 shrink-0 place-items-center rounded-full bg-[var(--success-bg)] text-[var(--success)]">
              <Users className="size-4" />
            </span>
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium">{member.name}</p>
              <p className="muted-text truncate text-xs">{member.email}</p>
            </div>
            <span className="muted-text tabular text-xs">{relative(member.last_seen_at)}</span>
          </li>
        ))}
        {staff.length === 0 && <Empty>{t('Şu anda çevrimiçi personel yok.')}</Empty>}
      </ul>
    </Card>
  )
}

/** ClientActivityWidget shows the latest successful client sign-ins. */
export function ClientActivityWidget({ logins }: { logins: ClientLogin[] }) {
  return (
    <Card>
      <CardHeader title={t('Müşteri etkinliği')} description={t('Son başarılı girişler')} action={<MoreLink to="/admin/logs?tab=logins" />} />
      <ul className="divide-y divide-[var(--border)]">
        {logins.map((login) => (
          <li key={login.id} className="flex items-center gap-3 px-5 py-2.5">
            <LogIn className="muted-text size-4 shrink-0" />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm">{login.identity}</p>
              <p className="muted-text font-mono text-xs">{login.ip_address}</p>
            </div>
            <span className="muted-text tabular text-xs" title={dateTime(login.date)}>{relative(login.date)}</span>
          </li>
        ))}
        {logins.length === 0 && <Empty>{t('Henüz müşteri girişi yok.')}</Empty>}
      </ul>
    </Card>
  )
}

/** TodoWidget is the operator's own open tasks with a one-click complete. */
export function TodoWidget({ todos }: { todos: Todo[] }) {
  const queryClient = useQueryClient()
  const complete = useMutation({
    mutationFn: (todo: Todo) => api.post('/admin/todos', { ...todo, status: 'completed' }),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['admin', 'dashboard'] }),
  })
  return (
    <Card>
      <CardHeader title={t('Yapılacaklar')} action={<MoreLink to="/admin/calendar?tab=todos" />} />
      <ul className="divide-y divide-[var(--border)]">
        {todos.map((todo) => (
          <li key={todo.id} className="flex items-center gap-3 px-5 py-2.5">
            <button
              type="button"
              aria-label={t('Tamamlandı olarak işaretle')}
              className="muted-text hover:text-[var(--success)]"
              onClick={() => complete.mutate(todo)}
            >
              <Circle className="size-4" />
            </button>
            <span className="min-w-0 flex-1 truncate text-sm">{todo.title}</span>
            {todo.due_date && <span className="muted-text tabular text-xs">{relative(todo.due_date)}</span>}
            {todo.priority === 'high' && <Badge tone="danger">{t('Yüksek')}</Badge>}
          </li>
        ))}
        {todos.length === 0 && (
          <Empty>
            <ClipboardList className="mx-auto mb-1 size-5" />
            {t('Açık göreviniz yok.')}
          </Empty>
        )}
      </ul>
    </Card>
  )
}

/** HealthWidget is the WHMCS "System Health Status" list. */
export function HealthWidget({ checks }: { checks: HealthCheck[] }) {
  const failing = checks.filter((check) => !check.ok).length
  return (
    <Card>
      <CardHeader
        title={t('Sistem sağlığı')}
        description={failing === 0 ? t('Tüm kontroller geçti') : t('{count} kontrol uyarı veriyor', { count: failing })}
        action={<MoreLink to="/admin/tools/system-info" />}
      />
      <ul className="divide-y divide-[var(--border)]">
        {checks.map((check) => (
          <li key={check.name} className="flex items-center gap-3 px-5 py-2.5">
            {check.ok
              ? <ShieldCheck className="size-4 shrink-0 text-[var(--success)]" />
              : <Activity className="size-4 shrink-0 text-[var(--danger)]" />}
            <div className="min-w-0 flex-1">
              <p className="text-sm font-medium">{t(HEALTH_LABELS[check.name] ?? check.name)}</p>
              <p className="muted-text truncate text-xs">{check.message}</p>
            </div>
            {!check.ok && <Zap className="size-4 text-[var(--warning)]" />}
          </li>
        ))}
      </ul>
    </Card>
  )
}
