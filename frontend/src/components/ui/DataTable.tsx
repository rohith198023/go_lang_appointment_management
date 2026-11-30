import { ChevronLeft, ChevronRight, Search } from 'lucide-react'
import { useMemo, useState, type ReactNode } from 'react'
import { Button } from './Button'
import { EmptyState } from './EmptyState'
import { TableSkeleton } from './Skeleton'

export interface Column<T> {
  key: string
  header: string
  render: (item: T) => ReactNode
  className?: string
}

interface DataTableProps<T> {
  data: T[]
  columns: Column<T>[]
  keyExtractor: (item: T) => string | number
  loading?: boolean
  error?: string | null
  onRetry?: () => void
  searchPlaceholder?: string
  searchFilter?: (item: T, query: string) => boolean
  filterOptions?: { label: string; value: string }[]
  statusFilter?: (item: T, selected: string) => boolean
  emptyTitle?: string
  emptyDescription?: string
  emptyIcon?: ReactNode
  pageSize?: number
  toolbarExtra?: ReactNode
}

export function DataTable<T>({
  data,
  columns,
  keyExtractor,
  loading = false,
  error = null,
  onRetry,
  searchPlaceholder = 'Search...',
  searchFilter,
  filterOptions,
  statusFilter,
  emptyTitle = 'No records found',
  emptyDescription = 'There are no items matching your current criteria.',
  emptyIcon,
  pageSize = 8,
  toolbarExtra,
}: DataTableProps<T>) {
  const [query, setQuery] = useState('')
  const [selectedFilter, setSelectedFilter] = useState('all')
  const [page, setPage] = useState(1)

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return data.filter((item) => {
      if (q && searchFilter && !searchFilter(item, q)) return false
      if (selectedFilter !== 'all' && statusFilter && !statusFilter(item, selectedFilter)) {
        return false
      }
      return true
    })
  }, [data, query, searchFilter, selectedFilter, statusFilter])

  const totalPages = Math.max(1, Math.ceil(filtered.length / pageSize))
  const safePage = Math.min(page, totalPages)
  const paginated = useMemo(() => {
    const start = (safePage - 1) * pageSize
    return filtered.slice(start, start + pageSize)
  }, [filtered, safePage, pageSize])

  const hasToolbar = Boolean(searchFilter || filterOptions || toolbarExtra)

  return (
    <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-surface)] shadow-[var(--shadow-xs)]">
      {hasToolbar && (
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-default)] px-4 py-3">
          <div className="flex flex-1 flex-wrap items-center gap-2.5">
            {searchFilter && (
              <div className="relative min-w-[200px] flex-1 sm:max-w-xs">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
                <input
                  type="search"
                  value={query}
                  onChange={(e) => {
                    setQuery(e.target.value)
                    setPage(1)
                  }}
                  placeholder={searchPlaceholder}
                  className="h-8 w-full rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] pl-8 pr-3 text-xs text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:border-[var(--accent-primary)] focus:outline-none"
                />
              </div>
            )}
            {filterOptions && (
              <select
                value={selectedFilter}
                onChange={(e) => {
                  setSelectedFilter(e.target.value)
                  setPage(1)
                }}
                aria-label="Filter records"
                className="h-8 rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] px-2.5 text-xs text-[var(--text-primary)] focus:border-[var(--accent-primary)] focus:outline-none"
              >
                <option value="all">All statuses</option>
                {filterOptions.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            )}
          </div>
          {toolbarExtra && <div className="flex items-center gap-2">{toolbarExtra}</div>}
        </div>
      )}

      {loading ? (
        <TableSkeleton rows={5} cols={columns.length} />
      ) : error ? (
        <div className="flex flex-col items-center justify-center px-6 py-12 text-center">
          <p className="text-sm font-medium text-rose-600 dark:text-rose-400">{error}</p>
          {onRetry && (
            <Button variant="secondary" size="sm" onClick={onRetry} className="mt-3">
              Retry
            </Button>
          )}
        </div>
      ) : filtered.length === 0 ? (
        <EmptyState icon={emptyIcon} title={emptyTitle} description={emptyDescription} />
      ) : (
        <>
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-default)] bg-[var(--bg-subtle)]/60">
                  {columns.map((col) => (
                    <th
                      key={col.key}
                      className={`whitespace-nowrap px-4 py-2.5 text-xs font-medium text-[var(--text-secondary)] ${col.className || ''}`}
                    >
                      {col.header}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-default)]">
                {paginated.map((item) => (
                  <tr
                    key={keyExtractor(item)}
                    className="transition-colors hover:bg-[var(--bg-subtle)]/50"
                  >
                    {columns.map((col) => (
                      <td
                        key={col.key}
                        className={`px-4 py-3 text-sm text-[var(--text-primary)] ${col.className || ''}`}
                      >
                        {col.render(item)}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {totalPages > 1 && (
            <div className="flex items-center justify-between border-t border-[var(--border-default)] px-4 py-2.5 text-xs text-[var(--text-secondary)]">
              <span className="tabular-nums">
                Showing {(safePage - 1) * pageSize + 1}–
                {Math.min(safePage * pageSize, filtered.length)} of {filtered.length}
              </span>
              <div className="flex items-center gap-1.5">
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={safePage <= 1}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                  aria-label="Previous page"
                >
                  <ChevronLeft className="h-3.5 w-3.5" />
                </Button>
                <span className="px-2 tabular-nums">
                  {safePage} / {totalPages}
                </span>
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={safePage >= totalPages}
                  onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                  aria-label="Next page"
                >
                  <ChevronRight className="h-3.5 w-3.5" />
                </Button>
              </div>
            </div>
          )}
        </>
      )}
    </div>
  )
}
