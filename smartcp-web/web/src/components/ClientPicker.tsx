import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Check, Search, X } from 'lucide-react'
import { fetchData } from '@/lib/api'
import { Input, Spinner } from '@/components/ui'
import { t } from '@/i18n'

interface ClientRow {
  id: number
  client_number: string
  first_name: string
  last_name: string
  company_name: string
  email: string
}

function label(client: ClientRow): string {
  const name = `${client.first_name} ${client.last_name}`.trim()
  return client.company_name ? `${name} — ${client.company_name}` : name
}

/** ClientPicker is a debounced search box that resolves to one client id. It
 *  keeps showing the chosen client's name after selection, so the operator can
 *  see who a record belongs to without another lookup. */
export function ClientPicker({
  value,
  onChange,
  id = 'client-picker',
}: {
  value: number
  onChange: (clientID: number) => void
  id?: string
}) {
  const [term, setTerm] = useState('')
  const [debounced, setDebounced] = useState('')
  const [chosen, setChosen] = useState<ClientRow | null>(null)

  useEffect(() => {
    const timer = setTimeout(() => setDebounced(term), 250)
    return () => clearTimeout(timer)
  }, [term])

  // Resolve an id supplied by the parent (editing an existing record).
  const existing = useQuery({
    queryKey: ['admin', 'client-lookup', value],
    queryFn: () => fetchData<{ client: ClientRow }>(`/admin/clients/${value}`),
    enabled: value > 0 && !chosen,
  })

  useEffect(() => {
    if (existing.data?.client && existing.data.client.id === value) {
      setChosen(existing.data.client)
    }
  }, [existing.data, value])

  const results = useQuery({
    queryKey: ['admin', 'client-search', debounced],
    queryFn: async () => {
      const envelope = await fetchData<ClientRow[]>('/admin/clients', {
        q: debounced,
        per_page: 8,
      })
      return envelope
    },
    enabled: debounced.length >= 2 && !chosen,
  })

  function clear() {
    setChosen(null)
    setTerm('')
    setDebounced('')
    onChange(0)
  }

  if (chosen) {
    return (
      <div className="flex items-center gap-2 rounded-lg border border-[var(--border)] px-3 py-2">
        <Check className="size-4 text-[var(--success)]" />
        <span className="min-w-0 flex-1 truncate text-sm">
          {label(chosen)}{' '}
          <span className="muted-text font-mono text-xs">{chosen.client_number}</span>
        </span>
        <button
          type="button"
          onClick={clear}
          aria-label={t('Müşteri seçimini kaldır')}
          className="rounded p-1 hover:bg-[var(--muted)]"
        >
          <X className="size-4" />
        </button>
      </div>
    )
  }

  return (
    <div className="relative">
      <div className="relative">
        <Search className="muted-text pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2" />
        <Input
          id={id}
          className="pl-9"
          value={term}
          onChange={(event) => setTerm(event.target.value)}
          placeholder={t('Ad, e-posta veya müşteri no ile ara…')}
          autoComplete="off"
        />
        {results.isFetching && (
          <Spinner className="absolute right-3 top-1/2 size-4 -translate-y-1/2" />
        )}
      </div>

      {debounced.length >= 2 && (
        <ul className="absolute z-20 mt-1 max-h-64 w-full overflow-y-auto rounded-lg border border-[var(--border)] bg-[var(--card)] shadow-lg">
          {(results.data ?? []).length === 0 && !results.isFetching ? (
            <li className="muted-text px-3 py-2 text-sm">{t('Sonuç yok')}</li>
          ) : (
            (results.data ?? []).map((client) => (
              <li key={client.id}>
                <button
                  type="button"
                  onClick={() => {
                    setChosen(client)
                    onChange(client.id)
                  }}
                  className="flex w-full flex-col items-start px-3 py-2 text-left hover:bg-[var(--muted)]"
                >
                  <span className="text-sm font-medium">{label(client)}</span>
                  <span className="muted-text text-xs">
                    {client.email} · {client.client_number}
                  </span>
                </button>
              </li>
            ))
          )}
        </ul>
      )}
    </div>
  )
}
