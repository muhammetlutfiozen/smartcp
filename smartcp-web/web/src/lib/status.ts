import type { Tone } from '@/components/ui'
import { t } from '@/i18n'

interface StatusInfo {
  label: string
  tone: Tone
}

const fallback: StatusInfo = { label: '—', tone: 'neutral' }

const serviceStatuses: Record<string, StatusInfo> = {
  pending: { label: t('Beklemede'), tone: 'warning' },
  active: { label: t('Aktif'), tone: 'success' },
  suspended: { label: t('Askıda'), tone: 'warning' },
  terminated: { label: t('Sonlandırıldı'), tone: 'danger' },
  cancelled: { label: t('İptal Edildi'), tone: 'neutral' },
  fraud: { label: t('Dolandırıcılık'), tone: 'danger' },
  completed: { label: t('Tamamlandı'), tone: 'info' },
}

const invoiceStatuses: Record<string, StatusInfo> = {
  draft: { label: t('Taslak'), tone: 'neutral' },
  unpaid: { label: t('Ödenmedi'), tone: 'warning' },
  paid: { label: t('Ödendi'), tone: 'success' },
  cancelled: { label: t('İptal'), tone: 'neutral' },
  refunded: { label: t('İade Edildi'), tone: 'info' },
  collections: { label: t('Tahsilatta'), tone: 'danger' },
  payment_pending: { label: t('Ödeme Bekleniyor'), tone: 'warning' },
}

const domainStatuses: Record<string, StatusInfo> = {
  pending: { label: t('Beklemede'), tone: 'warning' },
  pending_transfer: { label: t('Transfer Sürüyor'), tone: 'info' },
  active: { label: t('Aktif'), tone: 'success' },
  expired: { label: t('Süresi Doldu'), tone: 'danger' },
  cancelled: { label: t('İptal'), tone: 'neutral' },
  fraud: { label: t('Dolandırıcılık'), tone: 'danger' },
  transferred_away: { label: t('Transfer Edildi'), tone: 'neutral' },
  grace: { label: t('Ek Süre'), tone: 'warning' },
  redemption: { label: t('Kurtarma'), tone: 'danger' },
}

const orderStatuses: Record<string, StatusInfo> = {
  pending: { label: t('Beklemede'), tone: 'warning' },
  active: { label: t('Aktif'), tone: 'success' },
  fraud: { label: t('Dolandırıcılık'), tone: 'danger' },
  cancelled: { label: t('İptal'), tone: 'neutral' },
}

const ticketStatuses: Record<string, StatusInfo> = {
  open: { label: t('Açık'), tone: 'warning' },
  answered: { label: t('Yanıtlandı'), tone: 'success' },
  customer_reply: { label: t('Müşteri Yanıtı'), tone: 'danger' },
  on_hold: { label: t('Beklemede'), tone: 'neutral' },
  in_progress: { label: t('İşlemde'), tone: 'info' },
  closed: { label: t('Kapalı'), tone: 'neutral' },
}

const priorities: Record<string, StatusInfo> = {
  low: { label: t('Düşük'), tone: 'neutral' },
  medium: { label: t('Orta'), tone: 'warning' },
  high: { label: t('Yüksek'), tone: 'danger' },
}

const clientStatuses: Record<string, StatusInfo> = {
  active: { label: t('Aktif'), tone: 'success' },
  inactive: { label: t('Pasif'), tone: 'neutral' },
  closed: { label: t('Kapalı'), tone: 'danger' },
}

const billingCycles: Record<string, string> = {
  onetime: 'Tek Seferlik',
  monthly: t('Aylık'),
  quarterly: t('3 Aylık'),
  semiannually: t('6 Aylık'),
  annually: t('Yıllık'),
  biennially: t('2 Yıllık'),
  triennially: t('3 Yıllık'),
  free: t('Ücretsiz'),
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
