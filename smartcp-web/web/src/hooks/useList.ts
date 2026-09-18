import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { api, type PageMeta } from '@/lib/api'

export interface ListState {
  page: number
  setPage: (page: number) => void
  search: string
  setSearch: (search: string) => void
  sort: string
  setSort: (sort: string) => void
  filters: Record<string, string>
  setFilter: (key: string, value: string) => void
  resetFilters: () => void
}

// Reserved query keys; anything else in the URL is a filter.
const PAGE = 'page'
const SEARCH = 'q'
const SORT = 'sort'
const RESERVED = new Set([PAGE, SEARCH, SORT])

/** useListState holds the query parameters of a paginated screen in the URL,
 *  so a sidebar link like /admin/orders?status=pending lands on a filtered
 *  list, the back button steps through filter changes, and a reload keeps the
 *  operator where they were. */
export function useListState(defaultSort = '-id'): ListState {
  const [params, setParams] = useSearchParams()

  const page = Math.max(1, Number.parseInt(params.get(PAGE) ?? '1', 10) || 1)
  const search = params.get(SEARCH) ?? ''
  const sort = params.get(SORT) ?? defaultSort
  const filters = useMemo(() => {
    const out: Record<string, string> = {}
    params.forEach((value, key) => {
      if (!RESERVED.has(key) && value !== '') out[key] = value
    })
    return out
  }, [params])

  const update = useCallback(
    (mutate: (next: URLSearchParams) => void) => {
      setParams(
        (current) => {
          const next = new URLSearchParams(current)
          mutate(next)
          return next
        },
        { replace: true },
      )
    },
    [setParams],
  )

  return {
    page,
    setPage: (value) =>
      update((next) => {
        if (value <= 1) next.delete(PAGE)
        else next.set(PAGE, String(value))
      }),
    search,
    // Changing the query resets to the first page, otherwise the user can land
    // on an empty page of a shorter result set.
    setSearch: (value) =>
      update((next) => {
        if (value === '') next.delete(SEARCH)
        else next.set(SEARCH, value)
        next.delete(PAGE)
      }),
    sort,
    setSort: (value) =>
      update((next) => {
        if (value === defaultSort) next.delete(SORT)
        else next.set(SORT, value)
        next.delete(PAGE)
      }),
    filters,
    setFilter: (key, value) =>
      update((next) => {
        if (value === '') next.delete(key)
        else next.set(key, value)
        next.delete(PAGE)
      }),
    resetFilters: () =>
      update((next) => {
        const keys = Array.from(next.keys())
        for (const key of keys) next.delete(key)
      }),
  }
}

/** useList runs a paginated API query bound to a ListState. */
export function useList<T>(key: string, path: string, state: ListState, perPage = 25) {
  const query: Record<string, string | number> = {
    page: state.page,
    per_page: perPage,
    sort: state.sort,
  }
  if (state.search) query.q = state.search
  for (const [name, value] of Object.entries(state.filters)) {
    query[`filter.${name}`] = value
  }

  const result = useQuery({
    queryKey: [key, state.page, state.search, state.sort, state.filters, perPage],
    queryFn: async ({ signal }) => {
      const envelope = await api.get<T[]>(path, query, signal)
      return { rows: envelope.data ?? [], meta: envelope.meta }
    },
    placeholderData: keepPreviousData,
  })

  return {
    rows: result.data?.rows ?? [],
    meta: result.data?.meta as PageMeta | undefined,
    loading: result.isLoading,
    fetching: result.isFetching,
    error: result.error,
    refetch: result.refetch,
  }
}
