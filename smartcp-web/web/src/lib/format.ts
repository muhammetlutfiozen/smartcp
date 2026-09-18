/** Locale-aware formatting helpers. The locale follows the UI language. */

import { intlLocale, t } from '@/i18n'

const currencyFormatters = new Map<string, Intl.NumberFormat>()

function formatter(currency: string): Intl.NumberFormat {
  const key = intlLocale() + ':' + (currency || 'TRY')
  let existing = currencyFormatters.get(key)
  if (!existing) {
    existing = new Intl.NumberFormat(intlLocale(), {
      style: 'currency',
      currency: currency || 'TRY',
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    })
    currencyFormatters.set(key, existing)
  }
  return existing
}

/** money renders a decimal string or number as currency. */
export function money(value: string | number | null | undefined, currency = 'TRY'): string {
  const amount = typeof value === 'string' ? Number.parseFloat(value) : (value ?? 0)
  if (!Number.isFinite(amount)) return formatter(currency).format(0)
  try {
    return formatter(currency).format(amount)
  } catch {
    // An unknown ISO code should degrade rather than throw.
    return `${amount.toFixed(2)} ${currency}`
  }
}

/** number renders an integer with thousands separators. */
export function number(value: number | null | undefined): string {
  return new Intl.NumberFormat(intlLocale()).format(value ?? 0)
}

/** percent renders a ratio already expressed in percentage points. */
export function percent(value: number | null | undefined, digits = 1): string {
  const text = (value ?? 0).toFixed(digits)
  return intlLocale() === 'tr-TR' ? `%${text}` : `${text}%`
}

// Built per call rather than once: the locale can change while the app runs.
const dateFormat = () =>
  new Intl.DateTimeFormat(intlLocale(), { day: '2-digit', month: '2-digit', year: 'numeric' })

const dateTimeFormat = () =>
  new Intl.DateTimeFormat(intlLocale(), {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })

function toDate(value: string | Date | null | undefined): Date | null {
  if (!value) return null
  const date = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(date.getTime())) return null
  // The Go zero time reaches the client as year 1; treat it as absent.
  if (date.getFullYear() < 1970) return null
  return date
}

export function date(value: string | Date | null | undefined, fallback = '—'): string {
  const parsed = toDate(value)
  return parsed ? dateFormat().format(parsed) : fallback
}

export function dateTime(value: string | Date | null | undefined, fallback = '—'): string {
  const parsed = toDate(value)
  return parsed ? dateTimeFormat().format(parsed) : fallback
}

/** relative renders a human "3 gün önce" style distance. */
export function relative(value: string | Date | null | undefined): string {
  const parsed = toDate(value)
  if (!parsed) return '—'

  const rtf = new Intl.RelativeTimeFormat(intlLocale(), { numeric: 'auto' })
  const diffMs = parsed.getTime() - Date.now()
  const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ['year', 1000 * 60 * 60 * 24 * 365],
    ['month', 1000 * 60 * 60 * 24 * 30],
    ['day', 1000 * 60 * 60 * 24],
    ['hour', 1000 * 60 * 60],
    ['minute', 1000 * 60],
  ]
  for (const [unit, ms] of units) {
    if (Math.abs(diffMs) >= ms) return rtf.format(Math.round(diffMs / ms), unit)
  }
  return t('az önce')
}

/** daysUntil returns whole days from now, negative when already past. */
export function daysUntil(value: string | Date | null | undefined): number | null {
  const parsed = toDate(value)
  if (!parsed) return null
  return Math.ceil((parsed.getTime() - Date.now()) / (1000 * 60 * 60 * 24))
}

/** bytes renders a megabyte figure in the largest sensible unit. */
export function megabytes(value: number | null | undefined): string {
  const mb = value ?? 0
  if (mb <= 0) return 'Sınırsız'
  if (mb >= 1024 * 1024) return `${(mb / (1024 * 1024)).toFixed(2)} TB`
  if (mb >= 1024) return `${(mb / 1024).toFixed(1)} GB`
  return `${Math.round(mb)} MB`
}

/** usageRatio returns a 0-100 percentage, or null when the limit is unlimited. */
export function usageRatio(used?: number, limit?: number): number | null {
  if (!limit || limit <= 0) return null
  return Math.min(100, Math.round(((used ?? 0) / limit) * 100))
}

/** initials renders a compact avatar label. */
export function initials(name: string | null | undefined): string {
  const parts = (name ?? '').trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return '?'
  if (parts.length === 1) return parts[0].slice(0, 2).toLocaleUpperCase(intlLocale())
  return (parts[0][0] + parts[parts.length - 1][0]).toLocaleUpperCase(intlLocale())
}
