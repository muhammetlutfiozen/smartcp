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
const PaymentReturn = lazy(() => import('@/pages/client/PaymentReturn'))
const AdminUsers = lazy(() => import('@/pages/admin/Users'))
const AdminClientCreate = lazy(() => import('@/pages/admin/ClientCreate'))
const AdminServiceAddons = lazy(() => import('@/pages/admin/ServiceAddons'))
const AdminOrderCreate = lazy(() => import('@/pages/admin/OrderCreate'))
const AdminTicketCreate = lazy(() => import('@/pages/admin/TicketCreate'))
const BillingPages = lazy(() => import('@/pages/admin/Billing').then((m) => ({ default: m.InvoiceTotals })))
const BillableItemsPage = lazy(() => import('@/pages/admin/Billing').then((m) => ({ default: m.BillableItems })))
const DisputesPage = lazy(() => import('@/pages/admin/Billing').then((m) => ({ default: m.Disputes })))
const GatewayLogPage = lazy(() => import('@/pages/admin/Billing').then((m) => ({ default: m.GatewayLog })))
const DailyPerformancePage = lazy(() => import('@/pages/admin/ReportPages').then((m) => ({ default: m.DailyPerformance })))
const IncomeForecastPage = lazy(() => import('@/pages/admin/ReportPages').then((m) => ({ default: m.IncomeForecast })))
const AnnualIncomePage = lazy(() => import('@/pages/admin/ReportPages').then((m) => ({ default: m.AnnualIncome })))
const NewCustomersPage = lazy(() => import('@/pages/admin/ReportPages').then((m) => ({ default: m.NewCustomers })))
const TicketFeedbackPage = lazy(() => import('@/pages/admin/ReportPages').then((m) => ({ default: m.TicketFeedback })))
const InvoiceExportPage = lazy(() => import('@/pages/admin/ReportPages').then((m) => ({ default: m.InvoiceExport })))
const WhoisPage = lazy(() => import('@/pages/admin/ToolPages').then((m) => ({ default: m.WhoisTool })))
const DNSResolverPage = lazy(() => import('@/pages/admin/ToolPages').then((m) => ({ default: m.DNSResolverTool })))
const LinkTrackingPage = lazy(() => import('@/pages/admin/ToolPages').then((m) => ({ default: m.LinkTrackingTool })))
const IntegrationCodePage = lazy(() => import('@/pages/admin/ToolPages').then((m) => ({ default: m.IntegrationCodeTool })))
const DatabasePage = lazy(() => import('@/pages/admin/ToolPages').then((m) => ({ default: m.DatabaseTool })))
const CleanupPage = lazy(() => import('@/pages/admin/ToolPages').then((m) => ({ default: m.CleanupTool })))
const SystemInfoPage = lazy(() => import('@/pages/admin/ToolPages').then((m) => ({ default: m.SystemInfoTool })))
const SystemUpdatePage = lazy(() => import('@/pages/admin/ToolPages').then((m) => ({ default: m.SystemUpdateTool })))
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
    const loginPath = scope === 'admin' ? '/admin/login' : '/login'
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
        <Route path="/login" element={<RedirectIfAuthed><ClientLogin /></RedirectIfAuthed>} />
        <Route path="/register" element={<RedirectIfAuthed><Register /></RedirectIfAuthed>} />
        <Route path="/forgot-password" element={<ForgotPassword />} />
        <Route path="/reset-password" element={<ResetPassword />} />
        <Route path="/verify" element={<VerifyEmail />} />
        <Route path="/admin/login" element={<RedirectIfAuthed><AdminLogin /></RedirectIfAuthed>} />

        {/* Client area */}
        <Route
          path="/panel/panel-login/:kind/:id"
          element={<RequireAuth scope="client"><PanelRedirect /></RequireAuth>}
        />
        <Route path="/panel" element={<RequireAuth scope="client"><ClientLayout /></RequireAuth>}>
          <Route index element={<ClientDashboard />} />
          <Route path="services" element={<ClientServices />} />
          <Route path="services/:id" element={<ClientServiceDetail />} />
          <Route path="domains" element={<ClientDomains />} />
          <Route path="domains/:id" element={<ClientDomainDetail />} />
          <Route path="invoices" element={<ClientInvoices />} />
          <Route path="invoices/:id" element={<ClientInvoiceDetail />} />
          <Route path="payment/return" element={<PaymentReturn />} />
          <Route path="tickets" element={<ClientTickets />} />
          <Route path="tickets/:id" element={<ClientTicketDetail />} />
          <Route path="store" element={<ClientStore />} />
          <Route path="store/product/:id" element={<ClientProductConfigure />} />
          <Route path="cart" element={<ClientCart />} />
          <Route path="bundles" element={<ClientBundles />} />
          <Route path="billing" element={<ClientBilling />} />
          <Route path="profile" element={<ClientProfile />} />
          <Route path="affiliate" element={<ClientAffiliate />} />
          <Route path="payment-methods" element={<ClientPayMethods />} />
          <Route path="emails" element={<ClientEmails />} />
          <Route path="quotes" element={<ClientQuotes />} />
          <Route path="knowledgebase" element={<ClientKnowledgebase />} />
          <Route path="announcements" element={<ClientAnnouncements />} />
          <Route path="network-status" element={<ClientNetworkStatus />} />
          <Route path="downloads" element={<ClientDownloads />} />
        </Route>

        {/* Admin area */}
        {/* Opened in a new tab by the "Panele gir" links; no shell around it. */}
        <Route
          path="/admin/panel-login/:kind/:id"
          element={<RequireAuth scope="admin"><PanelRedirect /></RequireAuth>}
        />
        <Route path="/admin" element={<RequireAuth scope="admin"><AdminLayout /></RequireAuth>}>
          <Route index element={<AdminDashboard />} />
          <Route path="clients" element={<AdminClients />} />
          <Route path="users" element={<AdminUsers />} />
          <Route path="clients/new" element={<AdminClientCreate />} />
          <Route path="services/addons" element={<AdminServiceAddons />} />
          <Route path="orders/new" element={<AdminOrderCreate />} />
          <Route path="tickets/new" element={<AdminTicketCreate />} />
          <Route path="invoices/totals" element={<BillingPages />} />
          <Route path="billable-items" element={<BillableItemsPage />} />
          <Route path="disputes" element={<DisputesPage />} />
          <Route path="logs/gateway" element={<GatewayLogPage />} />
          <Route path="reports/daily-performance" element={<DailyPerformancePage />} />
          <Route path="reports/income-forecast" element={<IncomeForecastPage />} />
          <Route path="reports/annual-income" element={<AnnualIncomePage />} />
          <Route path="reports/new-customers" element={<NewCustomersPage />} />
          <Route path="reports/ticket-feedback" element={<TicketFeedbackPage />} />
          <Route path="reports/invoice-export" element={<InvoiceExportPage />} />
          <Route path="tools/whois" element={<WhoisPage />} />
          <Route path="tools/dns-resolver" element={<DNSResolverPage />} />
          <Route path="tools/link-tracking" element={<LinkTrackingPage />} />
          <Route path="tools/integration-code" element={<IntegrationCodePage />} />
          <Route path="tools/database" element={<DatabasePage />} />
          <Route path="tools/cleanup" element={<CleanupPage />} />
          <Route path="tools/system-info" element={<SystemInfoPage />} />
          <Route path="tools/system-update" element={<SystemUpdatePage />} />
          <Route path="clients/:id" element={<AdminClientDetail />} />
          <Route path="services" element={<AdminServices />} />
          <Route path="services/:id" element={<AdminServiceDetail />} />
          <Route path="domains" element={<AdminDomains />} />
          <Route path="domains/:id" element={<AdminDomainDetail />} />
          <Route path="orders" element={<AdminOrders />} />
          <Route path="orders/:id" element={<AdminOrderDetail />} />
          <Route path="invoices" element={<AdminInvoices />} />
          <Route path="invoices/:id" element={<AdminInvoiceDetail />} />
          <Route path="tickets" element={<AdminTickets />} />
          <Route path="tickets/:id" element={<AdminTicketDetail />} />
          <Route path="products" element={<AdminProducts />} />
          <Route path="servers" element={<AdminServers />} />
          <Route path="modules" element={<AdminModules />} />
          <Route path="addons" element={<AdminAddons />} />
          <Route path="addons/:slug" element={<AdminAddons />} />
          <Route path="settings" element={<AdminSettings />} />
          <Route path="reports" element={<AdminReports />} />
          <Route path="logs" element={<AdminLogs />} />
          <Route path="automation" element={<AdminAutomation />} />
          <Route path="affiliates" element={<AdminAffiliates />} />
          <Route path="content" element={<AdminContent />} />
          <Route path="transactions" element={<AdminTransactions />} />
          <Route path="search" element={<AdminSearch />} />
          <Route path="profile" element={<AdminProfile />} />
          <Route path="tools" element={<AdminTools />} />
          <Route path="quotes" element={<AdminQuotes />} />
          <Route path="calendar" element={<AdminAgenda />} />
        </Route>

        <Route path="*" element={<NotFound />} />
      </Routes>
    </Suspense>
  )
}
