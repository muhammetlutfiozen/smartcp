import { useCallback } from 'react'
import { useSearchParams } from 'react-router-dom'

/** useTabParam keeps a page's active tab in the ?tab= query parameter, so a
 *  sidebar link can open a specific tab and the browser's back button works
 *  between tabs. The signature matches useState for a drop-in swap. */
export function useTabParam(fallback: string): [string, (tab: string) => void] {
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') ?? fallback
  const setTab = useCallback(
    (next: string) => {
      setParams(
        (current) => {
          const copy = new URLSearchParams(current)
          if (next === fallback) copy.delete('tab')
          else copy.set('tab', next)
          return copy
        },
        { replace: true },
      )
    },
    [fallback, setParams],
  )
  return [tab, setTab]
}
