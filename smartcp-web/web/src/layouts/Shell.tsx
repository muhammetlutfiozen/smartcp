import { useEffect, useState, type ReactNode } from 'react'
import { NavLink, useLocation } from 'react-router-dom'
import { Menu, Moon, Sun, Monitor, LogOut, ChevronDown, UserCog, X, Languages } from 'lucide-react'
import { cn } from '@/lib/cn'
import { initials } from '@/lib/format'
import { useTheme } from '@/hooks/useTheme'
import { useAuth } from '@/hooks/useAuth'
import { Button } from '@/components/ui'
import { t, getLocale, setLocale, LOCALES } from '@/i18n'
import { api, tokens } from '@/lib/api'

export interface NavItem {
  to: string
  label: string
  icon?: ReactNode
  end?: boolean
  badge?: number
  permission?: string
  /** children turn the item into a collapsible group. The group opens on its
   *  own when one of its children matches the current location, and remembers
   *  what the user toggled. */
  children?: NavItem[]
}

export interface NavSection {
  title?: string
  items: NavItem[]
}

const linkClass = (isActive: boolean, nested = false) =>
  cn(
    'flex items-center gap-2.5 rounded-lg py-2 text-sm font-medium transition-colors',
    nested ? 'pl-9 pr-2.5' : 'px-2.5',
    isActive
      ? 'bg-[var(--info-bg)] text-[var(--primary)]'
      : 'muted-text hover:bg-[var(--muted)] hover:text-[var(--fg)]',
  )

function NavBadge({ value }: { value?: number }) {
  if (value === undefined || value <= 0) return null
  return (
    <span className="tabular rounded-full bg-[var(--accent)] px-1.5 py-0.5 text-2xs font-semibold text-white">
      {value > 99 ? '99+' : value}
    </span>
  )
}

/** isUnder reports whether the location sits inside a link's path, including
 *  a query-string variant of it (/admin/orders?status=pending). */
function isUnder(pathname: string, search: string, to: string, end = false) {
  const [path, query] = to.split('?')
  if (query) return pathname === path && search.includes(query)
  // An "end" link is the unfiltered list; it must not light up while a
  // sibling's filter is active.
  if (end) return pathname === path && search === ''
  return pathname === path || pathname.startsWith(path + '/')
}

/** NavEntry renders one sidebar item, or a collapsible group of them. */
function NavEntry({ item, pathname }: { item: NavItem; pathname: string }) {
  const location = useLocation()
  const inside = (item.children ?? []).some((child) =>
    isUnder(pathname, location.search, child.to),
  ) || isUnder(pathname, location.search, item.to)
  const [open, setOpen] = useState(inside)

  useEffect(() => {
    if (inside) setOpen(true)
  }, [inside])

  if (!item.children) {
    return (
      <li>
        <NavLink to={item.to} end={item.end} className={({ isActive }) => linkClass(isActive)}>
          <span className="shrink-0" aria-hidden>
            {item.icon}
          </span>
          <span className="flex-1 truncate">{item.label}</span>
          <NavBadge value={item.badge} />
        </NavLink>
      </li>
    )
  }

  const badge = item.badge ?? item.children.reduce((sum, child) => sum + (child.badge ?? 0), 0)

  return (
    <li>
      <button
        type="button"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
        className={cn(linkClass(inside && !open), 'w-full text-left')}
      >
        <span className="shrink-0" aria-hidden>
          {item.icon}
        </span>
        <span className="flex-1 truncate">{item.label}</span>
        {!open && <NavBadge value={badge} />}
        <ChevronDown
          className={cn('size-4 shrink-0 transition-transform', open ? 'rotate-180' : '')}
          aria-hidden
        />
      </button>
      {open && (
        <ul className="mt-0.5 space-y-0.5">
          {item.children.map((child) => (
            <li key={child.to}>
              <NavLink
                to={child.to}
                end={child.end}
                className={() => linkClass(isUnder(pathname, location.search, child.to, child.end), true)}
              >
                <span className="flex-1 truncate">{child.label}</span>
                <NavBadge value={child.badge} />
              </NavLink>
            </li>
          ))}
        </ul>
      )}
    </li>
  )
}

/** Shell is the application chrome both areas share: a collapsible sidebar,
 *  a sticky header and the routed content region. */
export function Shell({
  sections,
  brandHref,
  brandLabel,
  headerActions,
  children,
}: {
  sections: NavSection[]
  brandHref: string
  brandLabel: string
  headerActions?: ReactNode
  children: ReactNode
}) {
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const location = useLocation()
  const { actor, logout, can } = useAuth()

  // Navigating on a phone should always close the overlay sidebar.
  useEffect(() => {
    setSidebarOpen(false)
  }, [location.pathname])

  const allowed = (item: NavItem): NavItem | null => {
    if (item.permission && !can(item.permission)) return null
    if (!item.children) return item
    const children = item.children.map(allowed).filter((child): child is NavItem => child !== null)
    // A group whose every child is hidden has nothing to offer.
    if (children.length === 0) return null
    return { ...item, children }
  }
  const visible = sections
    .map((section) => ({
      ...section,
      items: section.items.map(allowed).filter((item): item is NavItem => item !== null),
    }))
    .filter((section) => section.items.length > 0)

  return (
    <div className="min-h-screen">
      <a href="#main" className="skip-link">
        {t('Ana içeriğe atla')}</a>

      {sidebarOpen && (
        <div
          className="fixed inset-0 z-30 bg-slate-950/50 lg:hidden"
          onClick={() => setSidebarOpen(false)}
          aria-hidden
        />
      )}

      <aside
        className={cn(
          'fixed inset-y-0 left-0 z-40 flex w-64 flex-col border-r border-[var(--border)]',
          'bg-[var(--sidebar)] transition-transform duration-200 lg:translate-x-0',
          sidebarOpen ? 'translate-x-0' : '-translate-x-full',
        )}
        aria-label={t('Ana gezinme')}
      >
        <div className="flex h-14 items-center justify-between gap-2 border-b border-[var(--border)] px-4">
          <NavLink to={brandHref} className="flex items-center gap-2.5 font-semibold">
            <span className="flex size-8 items-center justify-center rounded-lg bg-[var(--primary)] text-sm font-bold text-white">
              S</span>
            <span className="truncate">{brandLabel}</span>
          </NavLink>
          <Button
            variant="ghost"
            size="icon"
            className="lg:hidden"
            onClick={() => setSidebarOpen(false)}
            aria-label={t('Menüyü kapat')}
          >
            <X className="size-4" />
          </Button>
        </div>

        <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-4">
          {visible.map((section, index) => (
            <div key={section.title ?? index}>
              {section.title && <p className="data-label mb-1.5 px-2">{section.title}</p>}
              <ul className="space-y-0.5">
                {(section.items ?? []).map((item) => (
                  <NavEntry key={item.to} item={item} pathname={location.pathname} />
                ))}
              </ul>
            </div>
          ))}
        </nav>

        <div className="border-t border-[var(--border)] p-3">
          <UserMenu
            name={actor?.name ?? ''}
            email={actor?.email ?? ''}
            profileHref={actor?.scope === 'client' ? '/panel/profile' : '/admin/profile'}
            onLogout={logout}
          />
        </div>
      </aside>

      <div className="lg:pl-64">
        <header className="sticky top-0 z-20 flex h-14 items-center gap-3 border-b border-[var(--border)] bg-[var(--bg)]/85 px-4 backdrop-blur">
          <Button
            variant="ghost"
            size="icon"
            className="lg:hidden"
            onClick={() => setSidebarOpen(true)}
            aria-label={t('Menüyü aç')}
          >
            <Menu className="size-5" />
          </Button>
          <div className="flex flex-1 items-center gap-2">{headerActions}</div>
          <LanguageToggle />
          <ThemeToggle />
        </header>

        <main id="main" className="mx-auto max-w-[1600px] px-4 py-6 sm:px-6">
          {children}
        </main>
      </div>
    </div>
  )
}

function UserMenu({
  name,
  email,
  profileHref,
  onLogout,
}: {
  name: string
  email: string
  profileHref: string
  onLogout: () => void
}) {
  const [open, setOpen] = useState(false)

  return (
    <div className="relative">
      {open && (
        <div className="absolute bottom-full left-0 mb-2 w-full overflow-hidden rounded-lg border border-[var(--border)] bg-[var(--card)] shadow-lg">
          <NavLink
            to={profileHref}
            onClick={() => setOpen(false)}
            className="flex w-full items-center gap-2 px-3 py-2.5 text-sm hover:bg-[var(--muted)]"
          >
            <UserCog className="size-4" />
            {t('Profilim')}</NavLink>
          <button
            onClick={onLogout}
            className="flex w-full items-center gap-2 px-3 py-2.5 text-sm text-[var(--danger)] hover:bg-[var(--muted)]"
          >
            <LogOut className="size-4" />
            {t('Oturumu kapat')}</button>
        </div>
      )}
      <button
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
        className="flex w-full items-center gap-2.5 rounded-lg px-2 py-2 text-left transition-colors hover:bg-[var(--muted)]"
      >
        <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-[var(--muted)] text-xs font-semibold">
          {initials(name)}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-medium">{name || t('Kullanıcı')}</span>
          <span className="muted-text block truncate text-xs">{email}</span>
        </span>
        <ChevronDown className={cn('size-4 transition-transform', open && 'rotate-180')} />
      </button>
    </div>
  )
}

export function ThemeToggle() {
  const { theme, cycle } = useTheme()
  const label =
    theme === 'light' ? t('Açık tema') : theme === 'dark' ? t('Koyu tema') : t('Sistem teması')

  return (
    <Button variant="ghost" size="icon" onClick={cycle} aria-label={t('{0} — değiştir', { 0: label })} title={label}>
      {theme === 'light' ? (
        <Sun className="size-4" />
      ) : theme === 'dark' ? (
        <Moon className="size-4" />
      ) : (
        <Monitor className="size-4" />
      )}
    </Button>
  )
}

/** PageHeader is the consistent title block every screen opens with. */
export function PageHeader({
  title,
  description,
  actions,
  breadcrumb,
}: {
  title: string
  description?: ReactNode
  actions?: ReactNode
  breadcrumb?: ReactNode
}) {
  return (
    <div className="mb-6">
      {breadcrumb && <div className="muted-text mb-2 text-sm">{breadcrumb}</div>}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h1 className="text-xl font-semibold sm:text-2xl">{title}</h1>
          {description && <p className="muted-text mt-1 text-sm">{description}</p>}
        </div>
        {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
    </div>
  )
}

/** LanguageToggle switches the UI language. The choice is saved on the
 *  account first, when signed in, so it follows the user to other devices;
 *  setLocale then reloads the page in the new language. */
export function LanguageToggle() {
  const locale = getLocale()
  const next = LOCALES[(LOCALES.findIndex((entry) => entry.code === locale) + 1) % LOCALES.length]

  const change = async () => {
    if (tokens.access) {
      try {
        await api.put('/me/language', { language: next.code })
      } catch {
        // Not fatal: the local preference still applies on this device.
      }
    }
    setLocale(next.code)
  }

  return (
    <Button variant="ghost" size="sm" onClick={() => void change()} aria-label={t('Dil: {0}', { 0: next.label })} title={next.label}>
      <Languages className="size-4" />
      <span className="text-xs font-medium uppercase">{locale}</span>
    </Button>
  )
}
