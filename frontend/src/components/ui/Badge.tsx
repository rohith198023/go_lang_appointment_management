type BadgeVariant = 'neutral' | 'info' | 'success' | 'warning' | 'danger'

const variantMap: Record<BadgeVariant, string> = {
  neutral:
    'bg-[var(--bg-subtle)] text-[var(--text-secondary)] border-[var(--border-default)]',
  info: 'bg-blue-50 text-blue-700 border-blue-200 dark:bg-blue-950/50 dark:text-blue-300 dark:border-blue-900',
  success:
    'bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/50 dark:text-emerald-300 dark:border-emerald-900',
  warning:
    'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/50 dark:text-amber-300 dark:border-amber-900',
  danger:
    'bg-rose-50 text-rose-700 border-rose-200 dark:bg-rose-950/50 dark:text-rose-300 dark:border-rose-900',
}

export function Badge({
  children,
  variant = 'neutral',
  className = '',
}: {
  children: string
  variant?: BadgeVariant
  className?: string
}) {
  return (
    <span
      className={`inline-flex items-center rounded-md border px-2 py-0.5 text-xs font-medium capitalize ${variantMap[variant]} ${className}`}
    >
      {children.replace(/_/g, ' ')}
    </span>
  )
}

export function StatusBadge({ status }: { status?: string | null }) {
  const normalized = (status || '').toLowerCase()
  let variant: BadgeVariant = 'neutral'
  if (
    normalized === 'active' ||
    normalized === 'confirmed' ||
    normalized === 'completed' ||
    normalized === 'available'
  ) {
    variant = 'success'
  } else if (normalized === 'in_consultation' || normalized === 'called' || normalized === 'checked_in') {
    variant = 'info'
  } else if (
    normalized === 'waiting' ||
    normalized === 'pending_confirmation' ||
    normalized === 'requested' ||
    normalized === 'skipped' ||
    normalized === 'rescheduled'
  ) {
    variant = 'warning'
  } else if (
    normalized === 'cancelled' ||
    normalized === 'suspended' ||
    normalized === 'no_show' ||
    normalized === 'inactive'
  ) {
    variant = 'danger'
  }
  return <Badge variant={variant}>{status || 'Unknown'}</Badge>
}
