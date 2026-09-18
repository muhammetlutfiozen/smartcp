import { lazy, Suspense, type ReactNode } from 'react'
import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { useAuth } from '@/hooks/useAuth'
import { Spinner } from '@/components/ui'
import { AdminLayout } from '@/layouts/AdminLayout'
import { ClientLayout } from '@/layouts/ClientLayout'

/* Auth screens load eagerly: they are the first thing an anonymous visitor
   sees, so a second network round trip there is wasted time. */
import { ClientLogin } from '@/pages/auth/ClientLogin'
import { AdminLogin } from '@/pages/auth/AdminLogin'
import { Register } from '@/pages/auth/Register'
import { ForgotPassword } from '@/pages/auth/ForgotPassword'
import { ResetPassword } from '@/pages/auth/ResetPassword'
import { VerifyEmail } from '@/pages/auth/VerifyEmail'

const Landing = lazy(() => import('@/pages/public/Landing'))
const ClientDashboard = lazy(() => import('@/pages/client/Dashboard'))
const ClientServices = lazy(() => import('@/pages/client/Services'))
const ClientServiceDetail = lazy(() => import('@/pages/client/ServiceDetail'))
const ClientDomains = lazy(() => import('@/pages/client/Domains'))
const ClientDomainDetail = lazy(() => import('@/pages/client/DomainDetail'))
const ClientInvoices = lazy(() => import('@/pages/client/Invoices'))
const ClientInvoiceDetail = lazy(() => import('@/pages/client/InvoiceDetail'))
const ClientTickets = lazy(() => import('@/pages/client/Tickets'))
const ClientTicketDetail = lazy(() => import('@/pages/client/TicketDetail'))
const ClientStore = lazy(() => import('@/pages/client/Store'))
const ClientProfile = lazy(() => import('@/pages/client/Profile'))
const ClientAffiliate = lazy(() => import('@/pages/client/Affiliate'))
const ClientPayMethods = lazy(() => import('@/pages/client/PayMethods'))
const ClientEmails = lazy(() => import('@/pages/client/Emails'))
const ClientQuotes = lazy(() => import('@/pages/client/Quotes'))
const ClientKnowledgebase = lazy(() => import('@/pages/client/Knowledgebase'))
const ClientAnnouncements = lazy(() => import('@/pages/client/Announcements'))
const ClientNetworkStatus = lazy(() => import('@/pages/client/NetworkStatus'))
const ClientDownloads = lazy(() => import('@/pages/client/Downloads'))
const ClientProductConfigure = lazy(() => import('@/pages/client/ProductConfigure'))
const ClientCart = lazy(() => import('@/pages/client/Cart'))
const ClientBundles = lazy(() => import('@/pages/client/Bundles'))
const ClientBilling = lazy(() => import('@/pages/client/Billing'))

const AdminDashboard = lazy(() => import('@/pages/admin/Dashboard'))
const AdminClients = lazy(() => import('@/pages/admin/Clients'))
const AdminClientDetail = lazy(() => import('@/pages/admin/ClientDetail'))
const AdminServices = lazy(() => import('@/pages/admin/Services'))
const AdminServiceDetail = lazy(() => import('@/pages/admin/ServiceDetail'))
const AdminDomains = lazy(() => import('@/pages/admin/Domains'))
const AdminOrders = lazy(() => import('@/pages/admin/Orders'))
const AdminInvoices = lazy(() => import('@/pages/admin/Invoices'))
const AdminInvoiceDetail = lazy(() => import('@/pages/admin/InvoiceDetail'))
const AdminTickets = lazy(() => import('@/pages/admin/Tickets'))
const AdminTicketDetail = lazy(() => import('@/pages/admin/TicketDetail'))
const AdminProducts = lazy(() => import('@/pages/admin/Products'))
const AdminServers = lazy(() => import('@/pages/admin/Servers'))
const AdminModules = lazy(() => import('@/pages/admin/Modules'))
const AdminSettings = lazy(() => import('@/pages/admin/Settings'))
const AdminReports = lazy(() => import('@/pages/admin/Reports'))
const AdminLogs = lazy(() => import('@/pages/admin/Logs'))
const AdminAutomation = lazy(() => import('@/pages/admin/Automation'))
const AdminAffiliates = lazy(() => import('@/pages/admin/Affiliates'))
const AdminContent = lazy(() => import('@/pages/admin/Content'))
const AdminAddons = lazy(() => import('@/pages/admin/Addons'))
const PanelRedirect = lazy(() => import('@/pages/admin/PanelRedirect'))
const AdminTransactions = lazy(() => import('@/pages/admin/Transactions'))
const AdminSearch = lazy(() => import('@/pages/admin/Search'))
const AdminProfile = lazy(() => import('@/pages/admin/Profile'))
const AdminTools = lazy(() => import('@/pages/admin/Tools'))
const AdminQuotes = lazy(() => import('@/pages/admin/Quotes'))
const AdminAgenda = lazy(() => import('@/pages/admin/Agenda'))
const AdminOrderDetail = lazy(() => import('@/pages/admin/OrderDetail'))
const AdminDomainDetail = lazy(() => import('@/pages/admin/DomainDetail'))
const NotFound = lazy(() => import('@/pages/NotFound'))

function FullPageSpinner() {
  return (
    <div className="flex min-h-screen items-center justify-center">
      <Spinner className="size-7" />
    </div>
  )
}

/** RequireAuth gates a route tree behind a signed-in principal of one scope. */
function RequireAuth({ scope, children }: { scope: 'client' | 'admin'; children: ReactNode }) {
  const { actor, ready, isAdmin, isClient } = useAuth()
  const location = useLocation()

  if (!ready) return <FullPageSpinner />

  const authorised = scope === 'admin' ? isAdmin : isClient
  if (!actor || !authorised) {
    const loginPath = scope === 'admin' ? '/admin/giris' : '/giris'
    return <Navigate to={loginPath} state={{ from: location.pathname }} replace />
  }
  return <>{children}</>
}

/** RedirectIfAuthed keeps a signed-in user off the login screens. */
function RedirectIfAuthed({ children }: { children: ReactNode }) {
  const { ready, isAdmin, isClient } = useAuth()
  if (!ready) return <FullPageSpinner />
  if (isAdmin) return <Navigate to="/admin" replace />
  if (isClient) return <Navigate to="/panel" replace />
  return <>{children}</>
}

export function App() {
  return (
    <Suspense fallback={<FullPageSpinner />}>
      <Routes>
        {/* The marketing page is the site root; the panels live under a path. */}
        <Route path="/" element={<Landing />} />

        {/* Public authentication */}
        <Route path="/giris" element={<RedirectIfAuthed><ClientLogin /></RedirectIfAuthed>} />
        <Route path="/kayit" element={<RedirectIfAuthed><Register /></RedirectIfAuthed>} />
        <Route path="/sifremi-unuttum" element={<ForgotPassword />} />
        <Route path="/sifre-sifirla" element={<ResetPassword />} />
        <Route path="/dogrula" element={<VerifyEmail />} />
        <Route path="/admin/giris" element={<RedirectIfAuthed><AdminLogin /></RedirectIfAuthed>} />

        {/* Client area */}
        <Route
          path="/panel/panel-git/:kind/:id"
          element={<RequireAuth scope="client"><PanelRedirect /></RequireAuth>}
        />
        <Route path="/panel" element={<RequireAuth scope="client"><ClientLayout /></RequireAuth>}>
          <Route index element={<ClientDashboard />} />
          <Route path="hizmetler" element={<ClientServices />} />
          <Route path="hizmetler/:id" element={<ClientServiceDetail />} />
          <Route path="alan-adlari" element={<ClientDomains />} />
          <Route path="alan-adlari/:id" element={<ClientDomainDetail />} />
          <Route path="faturalar" element={<ClientInvoices />} />
          <Route path="faturalar/:id" element={<ClientInvoiceDetail />} />
          <Route path="destek" element={<ClientTickets />} />
          <Route path="destek/:id" element={<ClientTicketDetail />} />
          <Route path="magaza" element={<ClientStore />} />
          <Route path="magaza/urun/:id" element={<ClientProductConfigure />} />
          <Route path="sepet" element={<ClientCart />} />
          <Route path="paketler" element={<ClientBundles />} />
          <Route path="odeme-gecmisi" element={<ClientBilling />} />
          <Route path="profil" element={<ClientProfile />} />
          <Route path="ortaklik" element={<ClientAffiliate />} />
          <Route path="odeme-yontemleri" element={<ClientPayMethods />} />
          <Route path="eposta-gecmisi" element={<ClientEmails />} />
          <Route path="teklifler" element={<ClientQuotes />} />
          <Route path="bilgi-bankasi" element={<ClientKnowledgebase />} />
          <Route path="duyurular" element={<ClientAnnouncements />} />
          <Route path="ag-durumu" element={<ClientNetworkStatus />} />
          <Route path="indirmeler" element={<ClientDownloads />} />
        </Route>

        {/* Admin area */}
        {/* Opened in a new tab by the "Panele gir" links; no shell around it. */}
        <Route
          path="/admin/panel-git/:kind/:id"
          element={<RequireAuth scope="admin"><PanelRedirect /></RequireAuth>}
        />
        <Route path="/admin" element={<RequireAuth scope="admin"><AdminLayout /></RequireAuth>}>
          <Route index element={<AdminDashboard />} />
          <Route path="musteriler" element={<AdminClients />} />
          <Route path="musteriler/:id" element={<AdminClientDetail />} />
          <Route path="hizmetler" element={<AdminServices />} />
          <Route path="hizmetler/:id" element={<AdminServiceDetail />} />
          <Route path="alan-adlari" element={<AdminDomains />} />
          <Route path="alan-adlari/:id" element={<AdminDomainDetail />} />
          <Route path="siparisler" element={<AdminOrders />} />
          <Route path="siparisler/:id" element={<AdminOrderDetail />} />
          <Route path="faturalar" element={<AdminInvoices />} />
          <Route path="faturalar/:id" element={<AdminInvoiceDetail />} />
          <Route path="destek" element={<AdminTickets />} />
          <Route path="destek/:id" element={<AdminTicketDetail />} />
          <Route path="urunler" element={<AdminProducts />} />
          <Route path="sunucular" element={<AdminServers />} />
          <Route path="moduller" element={<AdminModules />} />
          <Route path="eklentiler" element={<AdminAddons />} />
          <Route path="eklentiler/:slug" element={<AdminAddons />} />
          <Route path="ayarlar" element={<AdminSettings />} />
          <Route path="raporlar" element={<AdminReports />} />
          <Route path="gunlukler" element={<AdminLogs />} />
          <Route path="otomasyon" element={<AdminAutomation />} />
          <Route path="ortaklik" element={<AdminAffiliates />} />
          <Route path="icerik" element={<AdminContent />} />
          <Route path="islemler" element={<AdminTransactions />} />
          <Route path="arama" element={<AdminSearch />} />
          <Route path="profilim" element={<AdminProfile />} />
          <Route path="araclar" element={<AdminTools />} />
          <Route path="teklifler" element={<AdminQuotes />} />
          <Route path="ajanda" element={<AdminAgenda />} />
        </Route>

        <Route path="*" element={<NotFound />} />
      </Routes>
    </Suspense>
  )
}
