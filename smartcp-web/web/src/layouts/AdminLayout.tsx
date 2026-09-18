import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  LayoutDashboard, Users, Receipt, ShoppingCart, LifeBuoy, Boxes, BarChart3, Settings,
  Search, ScrollText, Megaphone, Wrench, Key, Kanban, FileBarChart, Puzzle, Bell,
} from 'lucide-react'
import { Shell, type NavSection } from './Shell'
import { ErrorBoundary } from '@/components/ErrorBoundary'
import { useAddonPages } from '@/pages/admin/Addons'
import { NotificationBell } from '@/components/NotificationBell'
import { fetchData } from '@/lib/api'
import { Input } from '@/components/ui'
import { t } from '@/i18n'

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

  // Product groups become the children of "Ürün/Hizmetler", the way the
  // WHMCS menu splits services by group.
  const { data: productGroups } = useQuery({
    queryKey: ['admin', 'product-groups', 'nav'],
    queryFn: () => fetchData<{ id: number; name: string }[]>('/admin/product-groups'),
    staleTime: 300_000,
  })

  const sections: NavSection[] = [
    {
      items: [
        { to: '/admin', label: t('Kontrol Paneli'), icon: <LayoutDashboard className="size-4" />, end: true, permission: 'dashboard.view' },
      ],
    },
    {
      title: t('İşlemler'),
      items: [
        {
          to: '/admin/clients', label: t('Müşteriler'), icon: <Users className="size-4" />, permission: 'clients.view',
          children: [
            { to: '/admin/clients', label: t('Müşteri Göster/Ara'), end: true },
            { to: '/admin/users', label: t('Kullanıcıları Yönet') },
            { to: '/admin/clients/new', label: t('Yeni Müşteri Ekle'), permission: 'clients.create' },
            {
              to: '/admin/services', label: t('Ürün/Hizmetler'), permission: 'services.view',
              children: [
                { to: '/admin/services', label: t('Tüm Hizmetler'), end: true },
                ...(productGroups ?? []).map((group) => ({
                  to: `/admin/services?group_id=${group.id}`, label: group.name,
                })),
              ],
            },
            { to: '/admin/services/addons', label: t('Hizmet Eklentileri'), permission: 'services.view' },
            { to: '/admin/domains', label: t('Kayıtlı Alan Adları'), permission: 'domains.view' },
            { to: '/admin/services?tab=cancellations', label: t('İptal İstekleri'), permission: 'services.view' },
            { to: '/admin/affiliates', label: t('Satış Ortaklarını Yönet'), permission: 'affiliates.view' },
          ],
        },
        {
          to: '/admin/orders', label: t('Siparişler'), icon: <ShoppingCart className="size-4" />, badge: counts?.pending_orders, permission: 'orders.view',
          children: [
            { to: '/admin/orders', label: t('Tüm Siparişleri Listele'), end: true },
            { to: '/admin/orders?status=pending', label: t('Bekleyen Siparişler'), badge: counts?.pending_orders },
            { to: '/admin/orders?status=active', label: t('Aktif Siparişler') },
            { to: '/admin/orders?status=fraud', label: t('Sahte/Şüpheli Siparişler') },
            { to: '/admin/orders?status=cancelled', label: t('İptal Edilen Siparişler') },
            { to: '/admin/orders/new', label: t('Yeni Sipariş Ekle'), permission: 'orders.manage' },
          ],
        },
        {
          to: '/admin/invoices', label: t('Muhasebe'), icon: <Receipt className="size-4" />, badge: counts?.overdue_invoices, permission: 'invoices.view',
          children: [
            { to: '/admin/transactions', label: t('Mali İşlem Listesi') },
            { to: '/admin/invoices', label: t('Tüm Faturalar'), end: true },
            { to: '/admin/invoices?status=paid', label: t('Ödendi') },
            { to: '/admin/invoices?status=draft', label: t('Taslak') },
            { to: '/admin/invoices?status=unpaid', label: t('Ödenmedi') },
            { to: '/admin/invoices?status=overdue', label: t('Ödeme Tarihi Geçmiş'), badge: counts?.overdue_invoices },
            { to: '/admin/invoices?status=cancelled', label: t('İptal Edildi') },
            { to: '/admin/invoices?status=refunded', label: t('İade Edildi') },
            { to: '/admin/invoices?status=payment_pending', label: t('Ödeme Bekleniyor') },
            { to: '/admin/invoices/totals', label: t('Toplamlar') },
            { to: '/admin/billable-items', label: t('Faturalandırılabilir Öğeler') },
            { to: '/admin/quotes', label: t('Fiyat Teklifleri'), permission: 'quotes.view' },
            { to: '/admin/disputes', label: t('Anlaşmazlıklar') },
            { to: '/admin/logs/gateway', label: t('Gateway Günlüğü'), permission: 'logs.view' },
          ],
        },
        {
          to: '/admin/tickets', label: t('Destek'), icon: <LifeBuoy className="size-4" />, badge: counts?.open_tickets, permission: 'tickets.view',
          children: [
            { to: '/admin/tickets?assigned_to=me', label: t('Atanmış Destek Talepleri') },
            { to: '/admin/tickets?status=active', label: t('Tüm Aktif Talepler') },
            { to: '/admin/tickets?status=open', label: t('Açık'), badge: counts?.open_tickets },
            { to: '/admin/tickets?status=answered', label: t('Yanıtlandı') },
            { to: '/admin/tickets?status=customer_reply', label: t('Müşteri Yanıtı') },
            { to: '/admin/tickets?status=on_hold', label: t('Beklemede') },
            { to: '/admin/tickets?status=in_progress', label: t('İşlemde') },
            { to: '/admin/tickets?status=closed', label: t('Kapalı') },
            { to: '/admin/tickets/new', label: t('Yeni Destek Talebi Aç'), permission: 'tickets.reply' },
            { to: '/admin/tickets?tab=replies', label: t('Öntanımlı Cevaplar'), permission: 'support.content' },
            { to: '/admin/content?tab=announcements', label: t('Duyurular'), permission: 'support.content' },
            { to: '/admin/content?tab=downloads', label: t('Yüklemeler'), permission: 'support.content' },
            { to: '/admin/content?tab=knowledgebase', label: t('Bilgi Bankası'), permission: 'support.content' },
            { to: '/admin/content?tab=network', label: t('Network/Sistem Sorunları'), permission: 'support.content' },
          ],
        },
      ],
    },
    {
      title: t('Analiz'),
      items: [
        {
          to: '/admin/reports', label: t('Raporlar'), icon: <BarChart3 className="size-4" />, permission: 'reports.view',
          children: [
            { to: '/admin/reports', label: t('Genel Bakış'), end: true },
            { to: '/admin/reports/daily-performance', label: t('Günlük Performans') },
            { to: '/admin/reports/income-forecast', label: t('Gelir Tahmini') },
            { to: '/admin/reports/annual-income', label: t('Yıllık Gelir Raporu') },
            { to: '/admin/reports/new-customers', label: t('Yeni Müşteriler') },
            { to: '/admin/reports/ticket-feedback', label: t('Talep Geri Bildirim Puanları') },
            { to: '/admin/reports/invoice-export', label: t('Toplu Fatura PDF Dışa Aktarımı') },
          ],
        },
      ],
    },
    {
      title: t('Sistem'),
      items: [
        {
          to: '/admin/tools', label: t('Araçlar'), icon: <Wrench className="size-4" />, permission: 'tools.export',
          children: [
            { to: '/admin/tools/system-update', label: t('Sistem Güncelleme') },
            { to: '/admin/automation', label: t('Otomasyon Durumu'), permission: 'settings.view' },
            { to: '/admin/services?tab=queue', label: t('Modül Kuyruğu'), permission: 'settings.view' },
            { to: '/admin/products?tab=tlds', label: t('Kayıt TLD Sync'), permission: 'products.view' },
            { to: '/admin/tools?tab=mass-mail', label: t('E-posta Kampanyaları'), permission: 'tools.mass_mail' },
            { to: '/admin/tools/link-tracking', label: t('Link İzleme') },
            { to: '/admin/calendar?tab=calendar', label: t('Takvim') },
            { to: '/admin/calendar?tab=todos', label: t('Yapılacaklar Listesi') },
            { to: '/admin/tools/whois', label: t('WHOIS Sorgulama') },
            { to: '/admin/tools/dns-resolver', label: t('Alan Adı Çözücü') },
            { to: '/admin/tools/integration-code', label: t('Entegrasyon Kodu') },
            { to: '/admin/tools/database', label: t('Veritabanı Durumu') },
            { to: '/admin/tools/cleanup', label: t('Sistem Temizleme') },
            { to: '/admin/tools/system-info', label: t('Sistem Bilgisi') },
          ],
        },
        { to: '/admin/modules', label: t('Modüller'), icon: <Boxes className="size-4" />, permission: 'modules.view' },
        {
          to: '/admin/settings', label: t('Ayarlar'), icon: <Settings className="size-4" />, permission: 'settings.view',
          children: [
            { to: '/admin/settings?tab=general', label: t('Genel Ayarlar') },
            { to: '/admin/settings?tab=automation', label: t('Otomasyon Ayarları') },
            { to: '/admin/settings?tab=notifications', label: t('Bildirimler') },
            { to: '/admin/settings?tab=storage', label: t('Depolama Ayarları') },
            { to: '/admin/settings?tab=email', label: t('E-Posta Şablonları') },
            { to: '/admin/modules?tab=addon', label: t('İlave Modüller') },
            { to: '/admin/clients?tab=groups', label: t('Müşteri Grupları'), permission: 'clients.view' },
            { to: '/admin/settings?tab=fields', label: t('Özel Müşteri Alanları') },
            { to: '/admin/modules?tab=fraud', label: t('Sahtekarlık Koruması') },
            { to: '/admin/settings?tab=staff', label: t('Yöneticiler'), permission: 'staff.view' },
            { to: '/admin/settings?tab=staff#roles', label: t('Yönetici Yetkileri'), permission: 'staff.view' },
            { to: '/admin/settings?tab=two-factor', label: t('İki Aşamalı Doğrulama'), permission: 'staff.manage' },
            { to: '/admin/settings?tab=api', label: t('API Kimliklerini Yönet'), permission: 'staff.manage' },
            { to: '/admin/settings?tab=tax', label: t('Para Birimleri ve Vergi') },
            { to: '/admin/modules?tab=gateway', label: t('Ödeme Yöntemleri') },
            { to: '/admin/products?tab=promotions', label: t('Promosyonlar'), permission: 'products.view' },
            { to: '/admin/products', label: t('Ürün ve Hizmetler'), permission: 'products.view', end: true },
            { to: '/admin/products?tab=options', label: t('Yapılandırılabilir Seçenekler'), permission: 'products.view' },
            { to: '/admin/products?tab=addons', label: t('Ürün Eklentileri'), permission: 'products.view' },
            { to: '/admin/products?tab=bundles', label: t('Ürün Paketleri'), permission: 'products.view' },
            { to: '/admin/products?tab=tlds', label: t('Domain Ücretlendirmesi'), permission: 'products.view' },
            { to: '/admin/modules?tab=registrar', label: t('Domain Kayıt Operatörleri') },
            { to: '/admin/servers', label: t('Sunucular'), permission: 'servers.view', badge: counts?.servers_down },
            { to: '/admin/tickets?tab=departments', label: t('Destek Departmanları') },
            { to: '/admin/settings?tab=ticket-statuses', label: t('Destek Talebi Durumları') },
            { to: '/admin/tickets?tab=escalations', label: t('Yönlendirme/Aktarım Kuralları') },
            { to: '/admin/settings?tab=spam', label: t('Spam Kontrolü') },
            { to: '/admin/settings?tab=order-statuses', label: t('Sipariş Durumları') },
            { to: '/admin/settings?tab=security-questions', label: t('Güvenlik Soruları') },
            { to: '/admin/settings?tab=banned-ips', label: t('Yasaklı IP Adresleri') },
            { to: '/admin/settings?tab=banned-emails', label: t('Yasaklı E-postalar') },
            { to: '/admin/settings?tab=backup', label: t('Veritabanı Yedekleme') },
          ],
        },
        { to: '/admin/content', label: t('İçerik'), icon: <Megaphone className="size-4" />, permission: 'support.content' },
        { to: '/admin/logs', label: t('Günlükler'), icon: <ScrollText className="size-4" />, permission: 'logs.view' },
      ],
    },
  ]

  if (addonPages && addonPages.length > 0) {
    sections.push({
      title: t('Eklentiler'),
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
      brandLabel={t('Smart CP')}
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
            {t('Müşteri, hizmet, fatura veya talep ara')}</label>
          <Input
            id="admin-search"
            name="q"
            type="search"
            placeholder={t('Ara… (müşteri, alan adı, fatura no)')}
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
