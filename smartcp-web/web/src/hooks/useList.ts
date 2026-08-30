import { useState } from 'react'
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

/** useListState holds the query parameters of a paginated screen. */
export function useListState(defaultSort = '-id'): ListState {
  const [page, setPageValue] = useState(1)
  const [search, setSearchValue] = useState('')
  const [sort, setSortValue] = useState(defaultSort)
  const [filters, setFilters] = useState<Record<string, string>>({})

  return {
    page,
    setPage: setPageValue,
    search,
    // Changing the query resets to the first page, otherwise the user can land
    // on an empty page of a shorter result set.
    setSearch: (value) => {
      setSearchValue(value)
      setPageValue(1)
    },
    sort,
    setSort: (value) => {
      setSortValue(value)
      setPageValue(1)
    },
    filters,
    setFilter: (key, value) => {
      setFilters((current) => {
        const next = { ...current }
        if (value === '') delete next[key]
        else next[key] = value
        return next
      })
      setPageValue(1)
    },
    resetFilters: () => {
      setFilters({})
      setSearchValue('')
      setPageValue(1)
    },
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
