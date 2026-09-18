import { type ReactNode } from 'react'
import { ChevronLeft, ChevronRight, ArrowUpDown, Inbox } from 'lucide-react'
import { cn } from '@/lib/cn'
import type { PageMeta } from '@/lib/api'
import { Button, EmptyState, Skeleton } from './ui'
import { t } from '@/i18n'

export interface Column<T> {
  /** key doubles as the sort column sent to the API. */
  key: string
  header: ReactNode
  /** sortable marks the column as clickable for server side ordering. */
  sortable?: boolean
  align?: 'left' | 'right' | 'center'
  className?: string
  render: (row: T) => ReactNode
}

export interface DataTableProps<T> {
  columns: Column<T>[]
  rows: T[]
  loading?: boolean
  meta?: PageMeta
  onPageChange?: (page: number) => void
  sort?: string
  onSortChange?: (sort: string) => void
  rowKey: (row: T) => string | number
  onRowClick?: (row: T) => void
  empty?: { title: string; description?: string; action?: ReactNode }
  /** dense trims the row height for high-volume screens. */
  dense?: boolean
}

/** DataTable renders a server-paginated collection.
 *  The table itself scrolls horizontally so a wide column set never breaks the
 *  page layout on small screens. */
export function DataTable<T>({
  columns,
  rows,
  loading,
  meta,
  onPageChange,
  sort,
  onSortChange,
  rowKey,
  onRowClick,
  empty,
  dense,
}: DataTableProps<T>) {
  const currentColumn = sort?.replace(/^-/, '')
  const descending = sort?.startsWith('-') ?? false

  const toggleSort = (key: string) => {
    if (!onSortChange) return
    if (currentColumn === key) {
      onSortChange(descending ? key : `-${key}`)
      return
    }
    onSortChange(`-${key}`)
  }

  if (loading) {
    return (
      <div className="space-y-2 p-5" aria-busy="true">
        {Array.from({ length: 6 }).map((_, index) => (
          <Skeleton key={index} className="h-9" />
        ))}
      </div>
    )
  }

  if (rows.length === 0) {
    return (
      <EmptyState
        icon={<Inbox className="size-5" />}
        title={empty?.title ?? t('Kayıt bulunamadı')}
        description={empty?.description}
        action={empty?.action}
      />
    )
  }

  return (
    <div>
      <div className="overflow-x-auto">
        <table className="w-full min-w-max border-collapse text-sm">
          <thead>
            <tr className="border-b border-[var(--border)]">
              {columns.map((column) => (
                <th
                  key={column.key}
                  scope="col"
                  className={cn(
                    'data-label px-4 py-2.5 text-left font-medium whitespace-nowrap',
                    column.align === 'right' && 'text-right',
                    column.align === 'center' && 'text-center',
                  )}
                >
                  {column.sortable && onSortChange ? (
                    <button
                      onClick={() => toggleSort(column.key)}
                      className="inline-flex items-center gap-1 hover:text-[var(--fg)]"
                      aria-label={t('{0} sütununa göre sırala', { 0: String(column.header) })}
                    >
                      {column.header}
                      <ArrowUpDown
                        className={cn(
                          'size-3',
                          currentColumn === column.key ? 'text-[var(--primary)]' : 'opacity-40',
                        )}
                      />
                    </button>
                  ) : (
                    column.header
                  )}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr
                key={rowKey(row)}
                onClick={onRowClick ? () => onRowClick(row) : undefined}
                tabIndex={onRowClick ? 0 : undefined}
                onKeyDown={
                  onRowClick
                    ? (event) => {
                        if (event.key === 'Enter') onRowClick(row)
                      }
                    : undefined
                }
                className={cn(
                  'border-b border-[var(--border)] last:border-0 transition-colors',
                  onRowClick && 'cursor-pointer hover:bg-[var(--muted)]/60',
                )}
              >
                {columns.map((column) => (
                  <td
                    key={column.key}
                    className={cn(
                      'px-4 align-middle',
                      dense ? 'py-2' : 'py-3',
                      column.align === 'right' && 'text-right',
                      column.align === 'center' && 'text-center',
                      column.className,
                    )}
                  >
                    {column.render(row)}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {meta && meta.total_pages > 1 && onPageChange && (
        <Pagination meta={meta} onChange={onPageChange} />
      )}
    </div>
  )
}

export function Pagination({
  meta,
  onChange,
}: {
  meta: PageMeta
  onChange: (page: number) => void
}) {
  const from = (meta.page - 1) * meta.per_page + 1
  const to = Math.min(meta.page * meta.per_page, meta.total)

  return (
    <nav
      className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border)] px-4 py-3"
      aria-label={t('Sayfalama')}
    >
      <p className="muted-text tabular text-sm">
        {from}–{to} / {meta.total} {t('kayıt')}</p>
      <div className="flex items-center gap-1">
        <Button
          variant="outline"
          size="sm"
          disabled={meta.page <= 1}
          onClick={() => onChange(meta.page - 1)}
          aria-label={t('Önceki sayfa')}
        >
          <ChevronLeft className="size-4" />
          {t('Önceki')}</Button>
        <span className="tabular px-3 text-sm">
          {meta.page} / {meta.total_pages}
        </span>
        <Button
          variant="outline"
          size="sm"
          disabled={meta.page >= meta.total_pages}
          onClick={() => onChange(meta.page + 1)}
          aria-label={t('Sonraki sayfa')}
        >
          {t('Sonraki')}<ChevronRight className="size-4" />
        </Button>
      </div>
    </nav>
  )
}
