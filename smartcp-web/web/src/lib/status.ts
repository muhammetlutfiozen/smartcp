import type { Tone } from '@/components/ui'

interface StatusInfo {
  label: string
  tone: Tone
}

const fallback: StatusInfo = { label: '—', tone: 'neutral' }

const serviceStatuses: Record<string, StatusInfo> = {
  pending: { label: 'Beklemede', tone: 'warning' },
  active: { label: 'Aktif', tone: 'success' },
  suspended: { label: 'Askıda', tone: 'warning' },
  terminated: { label: 'Sonlandırıldı', tone: 'danger' },
  cancelled: { label: 'İptal Edildi', tone: 'neutral' },
  fraud: { label: 'Dolandırıcılık', tone: 'danger' },
  completed: { label: 'Tamamlandı', tone: 'info' },
}

const invoiceStatuses: Record<string, StatusInfo> = {
  draft: { label: 'Taslak', tone: 'neutral' },
  unpaid: { label: 'Ödenmedi', tone: 'warning' },
  paid: { label: 'Ödendi', tone: 'success' },
  cancelled: { label: 'İptal', tone: 'neutral' },
  refunded: { label: 'İade Edildi', tone: 'info' },
  collections: { label: 'Tahsilatta', tone: 'danger' },
  payment_pending: { label: 'Ödeme Bekleniyor', tone: 'warning' },
}

const domainStatuses: Record<string, StatusInfo> = {
  pending: { label: 'Beklemede', tone: 'warning' },
  pending_transfer: { label: 'Transfer Sürüyor', tone: 'info' },
  active: { label: 'Aktif', tone: 'success' },
  expired: { label: 'Süresi Doldu', tone: 'danger' },
  cancelled: { label: 'İptal', tone: 'neutral' },
  fraud: { label: 'Dolandırıcılık', tone: 'danger' },
  transferred_away: { label: 'Transfer Edildi', tone: 'neutral' },
  grace: { label: 'Ek Süre', tone: 'warning' },
  redemption: { label: 'Kurtarma', tone: 'danger' },
}

const orderStatuses: Record<string, StatusInfo> = {
  pending: { label: 'Beklemede', tone: 'warning' },
  active: { label: 'Aktif', tone: 'success' },
  fraud: { label: 'Dolandırıcılık', tone: 'danger' },
  cancelled: { label: 'İptal', tone: 'neutral' },
}

const ticketStatuses: Record<string, StatusInfo> = {
  open: { label: 'Açık', tone: 'warning' },
  answered: { label: 'Yanıtlandı', tone: 'success' },
  customer_reply: { label: 'Müşteri Yanıtı', tone: 'danger' },
  on_hold: { label: 'Beklemede', tone: 'neutral' },
  in_progress: { label: 'İşlemde', tone: 'info' },
  closed: { label: 'Kapalı', tone: 'neutral' },
}

const priorities: Record<string, StatusInfo> = {
  low: { label: 'Düşük', tone: 'neutral' },
  medium: { label: 'Orta', tone: 'warning' },
  high: { label: 'Yüksek', tone: 'danger' },
}

const clientStatuses: Record<string, StatusInfo> = {
  active: { label: 'Aktif', tone: 'success' },
  inactive: { label: 'Pasif', tone: 'neutral' },
  closed: { label: 'Kapalı', tone: 'danger' },
}

const billingCycles: Record<string, string> = {
  onetime: 'Tek Seferlik',
  monthly: 'Aylık',
  quarterly: '3 Aylık',
  semiannually: '6 Aylık',
  annually: 'Yıllık',
  biennially: '2 Yıllık',
  triennially: '3 Yıllık',
  free: 'Ücretsiz',
}

const maps = {
  service: serviceStatuses,
  invoice: invoiceStatuses,
  domain: domainStatuses,
  order: orderStatuses,
  ticket: ticketStatuses,
  priority: priorities,
  client: clientStatuses,
} as const

export type StatusKind = keyof typeof maps

/** status resolves a raw API status into a label and a colour tone. */
export function status(kind: StatusKind, value: string | null | undefined): StatusInfo {
  if (!value) return fallback
  return maps[kind][value] ?? { label: value, tone: 'neutral' }
}

/** cycleLabel renders a billing cycle in Turkish. */
export function cycleLabel(value: string | null | undefined): string {
  if (!value) return '—'
  return billingCycles[value] ?? value
}

/** cycleOptions lists the cycles an order form may offer. */
export const cycleOptions = Object.entries(billingCycles).map(([value, label]) => ({
  value,
  label,
}))
