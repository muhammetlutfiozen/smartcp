import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  LayoutDashboard, Users, Server, Globe, Receipt, ShoppingCart, LifeBuoy,
  Package, Boxes, BarChart3, Settings, Search, Bell, ScrollText, Percent,
  Handshake, Megaphone, HardDrive, Clock, Wrench, FileText, CalendarDays,
  Key, Kanban, FileBarChart, Puzzle,
} from 'lucide-react'
import { Shell, type NavSection } from './Shell'
import { ErrorBoundary } from '@/components/ErrorBoundary'
import { useAddonPages } from '@/pages/admin/Addons'
import { NotificationBell } from '@/components/NotificationBell'
import { fetchData } from '@/lib/api'
import { Input } from '@/components/ui'

/** ADDON_ICONS maps the icon name an addon declares to a rendered glyph. */
const ADDON_ICONS: Record<string, React.ReactNode> = {
  key: <Key className="size-4" />,
  kanban: <Kanban className="size-4" />,
  'file-chart': <FileBarChart className="size-4" />,
}

/** counters powers the sidebar badges: the queues staff must clear. */
interface DashboardCounts {
  counts: {
    pending_orders: number
    open_tickets: number
    overdue_invoices: number
    servers_down: number
  }
}

export function AdminLayout() {
  const navigate = useNavigate()
  const location = useLocation()

  const { data } = useQuery({
    queryKey: ['admin', 'sidebar-counts'],
    queryFn: () => fetchData<DashboardCounts>('/admin/dashboard'),
    // The badges only need to be roughly current.
    refetchInterval: 60_000,
    staleTime: 30_000,
  })
  const counts = data?.counts

  // Addon modules contribute their own screens; the sidebar shows whatever is
  // enabled rather than a hard-coded list.
  const { data: addonPages } = useAddonPages()

  const sections: NavSection[] = [
    {
      items: [
        { to: '/admin', label: 'Kontrol Paneli', icon: <LayoutDashboard className="size-4" />, end: true, permission: 'dashboard.view' },
        { to: '/admin/calendar', label: 'Ajanda', icon: <CalendarDays className="size-4" /> },
      ],
    },
    {
      title: 'İşlemler',
      items: [
        { to: '/admin/clients', label: 'Müşteriler', icon: <Users className="size-4" />, permission: 'clients.view' },
        { to: '/admin/orders', label: 'Siparişler', icon: <ShoppingCart className="size-4" />, badge: counts?.pending_orders, permission: 'orders.view' },
        { to: '/admin/services', label: 'Hizmetler', icon: <Server className="size-4" />, permission: 'services.view' },
        { to: '/admin/domains', label: 'Alan Adları', icon: <Globe className="size-4" />, permission: 'domains.view' },
        { to: '/admin/tickets', label: 'Destek', icon: <LifeBuoy className="size-4" />, badge: counts?.open_tickets, permission: 'tickets.view' },
      ],
    },
    {
      title: 'Finans',
      items: [
        { to: '/admin/invoices', label: 'Faturalar', icon: <Receipt className="size-4" />, badge: counts?.overdue_invoices, permission: 'invoices.view' },
        { to: '/admin/transactions', label: 'Ödeme İşlemleri', icon: <Percent className="size-4" />, permission: 'invoices.view' },
        { to: '/admin/quotes', label: 'Teklifler', icon: <FileText className="size-4" />, permission: 'quotes.view' },
        { to: '/admin/affiliates', label: 'Ortaklık', icon: <Handshake className="size-4" />, permission: 'affiliates.view' },
        { to: '/admin/reports', label: 'Raporlar', icon: <BarChart3 className="size-4" />, permission: 'reports.view' },
      ],
    },
    {
      title: 'Katalog',
      items: [
        { to: '/admin/products', label: 'Ürünler', icon: <Package className="size-4" />, permission: 'products.view' },
        { to: '/admin/servers', label: 'Sunucular', icon: <HardDrive className="size-4" />, badge: counts?.servers_down, permission: 'servers.view' },
        { to: '/admin/content', label: 'İçerik', icon: <Megaphone className="size-4" />, permission: 'support.content' },
      ],
    },
    {
      title: 'Sistem',
      items: [
        { to: '/admin/modules', label: 'Modüller', icon: <Boxes className="size-4" />, permission: 'modules.view' },
        { to: '/admin/automation', label: 'Otomasyon', icon: <Clock className="size-4" />, permission: 'settings.view' },
        { to: '/admin/settings', label: 'Ayarlar', icon: <Settings className="size-4" />, permission: 'settings.view' },
        { to: '/admin/tools', label: 'Araçlar', icon: <Wrench className="size-4" />, permission: 'tools.export' },
        { to: '/admin/logs', label: 'Günlükler', icon: <ScrollText className="size-4" />, permission: 'logs.view' },
      ],
    },
  ]

  if (addonPages && addonPages.length > 0) {
    sections.push({
      title: 'Eklentiler',
      items: addonPages.map((page) => ({
        to: `/admin/addons/${page.slug}`,
        label: page.title,
        icon: ADDON_ICONS[page.icon] ?? <Puzzle className="size-4" />,
        permission: page.permission,
      })),
    })
  }

  return (
    <Shell
      sections={sections}
      brandHref="/admin"
      brandLabel="Smart CP"
      headerActions={
        <div className="flex w-full items-center gap-2">
        <form
          role="search"
          className="relative w-full max-w-sm"
          onSubmit={(event) => {
            event.preventDefault()
            const value = new FormData(event.currentTarget).get('q')
            if (value) navigate(`/admin/search?q=${encodeURIComponent(String(value))}`)
          }}
        >
          <Search className="muted-text pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2" />
          <label htmlFor="admin-search" className="sr-only">
            Müşteri, hizmet, fatura veya talep ara
          </label>
          <Input
            id="admin-search"
            name="q"
            type="search"
            placeholder="Ara… (müşteri, alan adı, fatura no)"
            className="h-9 pl-9"
          />
        </form>
        <NotificationBell />
        </div>
      }
    >
      <ErrorBoundary resetKey={location.pathname}>
        <Outlet />
      </ErrorBoundary>
    </Shell>
  )
}

export { Bell }
