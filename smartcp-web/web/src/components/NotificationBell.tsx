import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { Bell, CheckCheck } from 'lucide-react'
import { api, fetchData } from '@/lib/api'
import { relative } from '@/lib/format'
import { Button } from '@/components/ui'
import { cn } from '@/lib/cn'
import { t } from '@/i18n'

interface Notification {
  id: number
  title: string
  message: string
  level: string
  link: string
  created_at: string
}

const LEVEL_COLOURS: Record<string, string> = {
  info: 'bg-[var(--info-bg)] text-[var(--primary)]',
  success: 'bg-[var(--success-bg)] text-[var(--success)]',
  warning: 'bg-[var(--warning-bg)] text-[var(--warning)]',
  error: 'bg-[var(--danger-bg)] text-[var(--danger)]',
}

/** NotificationBell polls the staff notification feed and lets the operator
 *  clear it. Unread notifications are the only ones the API returns, so the
 *  list length is the badge count. */
export function NotificationBell({ scope = 'admin' }: { scope?: 'admin' | 'client' }) {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const containerRef = useRef<HTMLDivElement>(null)
  const base = scope === 'admin' ? '/admin' : '/client'

  const { data } = useQuery({
    queryKey: [scope, 'notifications'],
    queryFn: () => fetchData<Notification[]>(`${base}/notifications`),
    refetchInterval: 60_000,
  })

  const markRead = useMutation({
    mutationFn: (ids?: number[]) => api.post(`${base}/notifications/read`, { ids: ids ?? [] }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: [scope, 'notifications'] }),
  })

  // Clicking anywhere else closes the panel.
  useEffect(() => {
    if (!open) return
    function onClick(event: MouseEvent) {
      if (!containerRef.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onClick)
    return () => document.removeEventListener('mousedown', onClick)
  }, [open])

  const items = data ?? []

  return (
    <div className="relative" ref={containerRef}>
      <Button
        variant="ghost"
        size="icon"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
        aria-label={
          items.length > 0 ? t('Bildirimler — {0} okunmamış', { 0: items.length }) : t('Bildirimler')
        }
      >
        <Bell className="size-4" />
        {items.length > 0 && (
          <span className="absolute right-1 top-1 flex size-4 items-center justify-center rounded-full bg-[var(--danger)] text-[10px] font-semibold text-white">
            {items.length > 9 ? '9+' : items.length}
          </span>
        )}
      </Button>

      {open && (
        <div className="absolute right-0 z-30 mt-2 w-80 overflow-hidden rounded-lg border border-[var(--border)] bg-[var(--card)] shadow-lg">
          <div className="flex items-center justify-between border-b border-[var(--border)] px-3 py-2">
            <span className="text-sm font-semibold">{t('Bildirimler')}</span>
            {items.length > 0 && (
              <button
                type="button"
                onClick={() => markRead.mutate(undefined)}
                className="flex items-center gap-1 text-xs text-[var(--primary)] hover:underline"
              >
                <CheckCheck className="size-3.5" />
                {t('Tümünü okundu işaretle')}</button>
            )}
          </div>

          {items.length === 0 ? (
            <p className="muted-text px-3 py-6 text-center text-sm">{t('Okunmamış bildirim yok.')}</p>
          ) : (
            <ul className="max-h-96 divide-y divide-[var(--border)] overflow-y-auto">
              {items.map((notification) => {
                const body = (
                  <>
                    <div className="flex items-start gap-2">
                      <span
                        className={cn(
                          'mt-0.5 size-2 shrink-0 rounded-full',
                          LEVEL_COLOURS[notification.level] ?? LEVEL_COLOURS.info,
                        )}
                        aria-hidden
                      />
                      <div className="min-w-0">
                        <p className="text-sm font-medium">{notification.title}</p>
                        {notification.message && (
                          <p className="muted-text text-xs">{notification.message}</p>
                        )}
                        <p className="muted-text mt-0.5 text-[11px]">
                          {relative(notification.created_at)}
                        </p>
                      </div>
                    </div>
                  </>
                )
                return (
                  <li key={notification.id} className="px-3 py-2.5 hover:bg-[var(--muted)]">
                    {notification.link ? (
                      <Link
                        to={notification.link}
                        onClick={() => {
                          markRead.mutate([notification.id])
                          setOpen(false)
                        }}
                      >
                        {body}
                      </Link>
                    ) : (
                      <button
                        type="button"
                        className="w-full text-left"
                        onClick={() => markRead.mutate([notification.id])}
                      >
                        {body}
                      </button>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      )}
    </div>
  )
}
