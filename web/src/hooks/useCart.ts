import { useCallback, useEffect, useState } from 'react'

/** CartItem mirrors the services.CartItem contract the API prices and orders. */
export interface CartItem {
  type: 'product' | 'addon' | 'domain_register' | 'domain_transfer' | 'domain_renew'
  product_id?: number
  addon_id?: number
  domain?: string
  billing_cycle?: string
  quantity?: number
  years?: number
  config_options?: Record<number, string>
  addons?: number[]
  epp_code?: string
  id_protection?: boolean
  /** label is display-only and stripped before the basket is sent: the API
   *  rejects unknown fields. */
  label?: string
}

/** apiItems drops the display-only fields the API's strict decoder rejects. */
export function apiItems(items: CartItem[]): Omit<CartItem, 'label'>[] {
  return items.map(({ label: _label, ...rest }) => rest)
}

const KEY = 'scp-cart'

/** read pulls the basket out of storage, tolerating private-browsing errors. */
function read(): CartItem[] {
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed) ? (parsed as CartItem[]) : []
  } catch {
    return []
  }
}

function write(items: CartItem[]) {
  try {
    localStorage.setItem(KEY, JSON.stringify(items))
  } catch {
    /* private browsing: the basket simply does not survive a reload */
  }
  // Other components of the same tab listen for this to stay in sync.
  window.dispatchEvent(new CustomEvent('scp-cart-changed'))
}

/** useCart holds the basket in localStorage so it survives a page reload and a
 *  detour through the domain search. */
export function useCart() {
  const [items, setItems] = useState<CartItem[]>(read)

  useEffect(() => {
    const sync = () => setItems(read())
    window.addEventListener('scp-cart-changed', sync)
    window.addEventListener('storage', sync)
    return () => {
      window.removeEventListener('scp-cart-changed', sync)
      window.removeEventListener('storage', sync)
    }
  }, [])

  const add = useCallback((item: CartItem) => {
    const next = [...read(), item]
    write(next)
    setItems(next)
  }, [])

  const removeAt = useCallback((index: number) => {
    const next = read().filter((_, i) => i !== index)
    write(next)
    setItems(next)
  }, [])

  const clear = useCallback(() => {
    write([])
    setItems([])
  }, [])

  return { items, add, removeAt, clear, count: items.length }
}
