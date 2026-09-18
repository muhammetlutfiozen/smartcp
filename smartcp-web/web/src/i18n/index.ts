import { useEffect, useState } from 'react'
import en from './en.json'

export type Locale = 'tr' | 'en'

/** LOCALES lists what the UI ships, for the language switcher. */
export const LOCALES: { code: Locale; label: string }[] = [
  { code: 'tr', label: 'Türkçe' },
  { code: 'en', label: 'English' },
]

const STORAGE_KEY = 'smartcp.locale'

/** Turkish is the source language: its "dictionary" is the identity, and the
 *  key of every string is the Turkish text itself. Other languages map that
 *  text to a translation; a missing entry falls back to the key, so an
 *  untranslated string is never blank. */
const dictionaries: Record<Locale, Record<string, string>> = {
  tr: {},
  en: en as Record<string, string>,
}

export function isLocale(value: unknown): value is Locale {
  return value === 'tr' || value === 'en'
}

function detect(): Locale {
  try {
    const stored = localStorage.getItem(STORAGE_KEY)
    if (stored === 'tr' || stored === 'en') return stored
  } catch {
    // storage may be unavailable (private mode); fall through
  }
  return navigator.language?.toLowerCase().startsWith('en') ? 'en' : 'tr'
}

let current: Locale = detect()
document.documentElement.lang = current

export function getLocale(): Locale {
  return current
}

/** setLocale persists the choice and reloads. A reload, rather than a live
 *  re-render, is deliberate: module-level tables (status labels, option
 *  lists) call t() once when they are built, and the query cache holds
 *  responses whose formatted fields belong to the old language. */
export function setLocale(locale: Locale) {
  if (locale === current) return
  current = locale
  document.documentElement.lang = locale
  try {
    localStorage.setItem(STORAGE_KEY, locale)
  } catch {
    // ignore
  }
  window.dispatchEvent(new Event('smartcp:locale'))
  window.location.reload()
}

/** t translates a string. Placeholders are written as {name} and filled from
 *  vars, after translation, so word order can differ per language. */
export function t(key: string, vars?: Record<string, string | number | null | undefined>): string {
  let out = dictionaries[current][key] ?? key
  if (vars) {
    for (const [name, value] of Object.entries(vars)) {
      out = out.split(`{${name}}`).join(value == null ? '' : String(value))
    }
  }
  return out
}

/** useLocale re-renders its caller when the language changes. The root uses
 *  it to remount the tree, which is what makes plain t() calls safe: they read
 *  the locale at render time and the whole app renders again on a switch. */
export function useLocale(): Locale {
  const [locale, setState] = useState<Locale>(current)
  useEffect(() => {
    const handler = () => setState(current)
    window.addEventListener('smartcp:locale', handler)
    return () => window.removeEventListener('smartcp:locale', handler)
  }, [])
  return locale
}

/** intlLocale is the BCP 47 tag for number and date formatting. */
export function intlLocale(): string {
  return current === 'en' ? 'en-GB' : 'tr-TR'
}

/** applyAccountLocale switches to the language saved on the signed-in
 *  account. It is a no-op for unknown values and for the current language,
 *  so it never loops through the reload in setLocale. */
export function applyAccountLocale(language: string | undefined) {
  if (isLocale(language) && language !== current) setLocale(language)
}
