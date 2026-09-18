import { Outlet, useLocation } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  LayoutDashboard, Server, Globe, Receipt, LifeBuoy, ShoppingBag,
  User, Handshake, Mail, CreditCard, FileText, BookOpen, Megaphone,
  Activity, FileDown, ShoppingCart, Package, Wallet,
} from 'lucide-react'
import { Link } from 'react-router-dom'
import { Shell, type NavSection } from './Shell'
import { ErrorBoundary } from '@/components/ErrorBoundary'
import { NotificationBell } from '@/components/NotificationBell'
import { useCart } from '@/hooks/useCart'
import { fetchData } from '@/lib/api'
import { useAuth } from '@/hooks/useAuth'
import { money } from '@/lib/format'
import { Badge } from '@/components/ui'
import { t } from '@/i18n'

interface Summary {
  summary: {
    unpaid_invoices: number
    open_tickets: number
    credit: string
  }
}

export function ClientLayout() {
  const location = useLocation()
  const { client } = useAuth()

  const { data } = useQuery({
    queryKey: ['client', 'sidebar-summary'],
    queryFn: () => fetchData<Summary>('/client/dashboard'),
    refetchInterval: 120_000,
    staleTime: 60_000,
  })
  const summary = data?.summary

  const sections: NavSection[] = [
    {
      items: [
        { to: '/panel', label: t('Genel Bakış'), icon: <LayoutDashboard className="size-4" />, end: true },
        { to: '/panel/services', label: t('Hizmetlerim'), icon: <Server className="size-4" /> },
        { to: '/panel/domains', label: t('Alan Adlarım'), icon: <Globe className="size-4" /> },
      ],
    },
    {
      title: t('Finans'),
      items: [
        { to: '/panel/invoices', label: t('Faturalarım'), icon: <Receipt className="size-4" />, badge: summary?.unpaid_invoices },
        { to: '/panel/quotes', label: t('Tekliflerim'), icon: <FileText className="size-4" /> },
        { to: '/panel/billing', label: t('Ödeme Geçmişi'), icon: <Wallet className="size-4" /> },
        { to: '/panel/payment-methods', label: t('Ödeme Yöntemleri'), icon: <CreditCard className="size-4" /> },
        { to: '/panel/affiliate', label: t('Ortaklık Programı'), icon: <Handshake className="size-4" /> },
      ],
    },
    {
      title: t('Destek'),
      items: [
        { to: '/panel/tickets', label: t('Destek Taleplerim'), icon: <LifeBuoy className="size-4" />, badge: summary?.open_tickets },
        { to: '/panel/knowledgebase', label: t('Bilgi Bankası'), icon: <BookOpen className="size-4" /> },
        { to: '/panel/announcements', label: t('Duyurular'), icon: <Megaphone className="size-4" /> },
        { to: '/panel/network-status', label: t('Ağ Durumu'), icon: <Activity className="size-4" /> },
        { to: '/panel/downloads', label: t('İndirmeler'), icon: <FileDown className="size-4" /> },
        { to: '/panel/emails', label: t('E-posta Geçmişi'), icon: <Mail className="size-4" /> },
      ],
    },
    {
      title: t('Hesap'),
      items: [
        { to: '/panel/store', label: t('Yeni Sipariş'), icon: <ShoppingBag className="size-4" /> },
        { to: '/panel/bundles', label: t('Paket Teklifleri'), icon: <Package className="size-4" /> },
        { to: '/panel/profile', label: t('Hesap Ayarları'), icon: <User className="size-4" /> },
      ],
    },
  ]

  return (
    <Shell
      sections={sections}
      brandHref="/panel"
      brandLabel={t('Smart CP')}
      headerActions={
        <div className="flex w-full items-center justify-between gap-2">
          {client ? (
            <div className="flex items-center gap-2">
              <span className="muted-text hidden text-sm sm:inline">{t('Bakiye')}</span>
              <Badge tone={Number(client.credit) > 0 ? 'success' : 'neutral'}>
                {money(client.credit, client.currency)}
              </Badge>
            </div>
          ) : (
            <span />
          )}
          <div className="flex items-center gap-1">
            <CartLink />
            <NotificationBell scope="client" />
          </div>
        </div>
      }
    >
      <ErrorBoundary resetKey={location.pathname}>
        <Outlet />
      </ErrorBoundary>
    </Shell>
  )
}

/** CartLink shows the basket badge in the header so an in-progress order is
 *  never lost behind a navigation. */
function CartLink() {
  const { count } = useCart()
  if (count === 0) return null

  return (
    <Link
      to="/panel/cart"
      className="relative flex size-9 items-center justify-center rounded-lg transition-colors hover:bg-[var(--muted)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]"
      aria-label={t('Sepet — {0} kalem', { 0: count })}
    >
      <ShoppingCart className="size-4" />
      <span className="absolute right-1 top-1 flex size-4 items-center justify-center rounded-full bg-[var(--accent)] text-[10px] font-semibold text-white">
        {count > 9 ? '9+' : count}
      </span>
    </Link>
  )
}
