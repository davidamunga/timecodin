import { Skeleton } from '@/components/base/skeleton/skeleton'

/** Placeholders in the shape of what is on its way, so nothing jumps when the
 * data lands. Screen readers hear "Loading" once, from the wrapper. */

function Busy({ label, className, children }: { label: string; className?: string; children: React.ReactNode }) {
  return (
    <div className={className} role="status" aria-busy="true" aria-label={label}>
      {children}
    </div>
  )
}

/** Rows like a list or table: a name on the left, a figure on the right. */
export function RowsSkeleton({ rows = 5, label = 'Loading' }: { rows?: number; label?: string }) {
  const widths = ['w-32', 'w-24', 'w-40', 'w-28', 'w-20', 'w-36', 'w-24', 'w-32']
  return (
    <Busy label={label} className="flex flex-col">
      {Array.from({ length: rows }, (_, i) => (
        <div
          // biome-ignore lint/suspicious/noArrayIndexKey: identical placeholders that never move
          key={i}
          className="flex items-center justify-between gap-4 border-b border-separator-border py-3 last:border-b-0"
        >
          <Skeleton shape="text" className={`h-3.5 ${widths[i % widths.length]}`} />
          <Skeleton shape="text" className="h-3.5 w-14" />
        </div>
      ))}
    </Busy>
  )
}

/** A few lines of text, for small panels such as settings sections. */
export function LinesSkeleton({ label = 'Loading' }: { label?: string }) {
  return (
    <Busy label={label} className="flex flex-col gap-2.5 py-2">
      <Skeleton shape="text" className="h-3.5 w-2/3" />
      <Skeleton shape="text" className="h-3.5 w-1/2" />
      <Skeleton shape="text" className="h-3.5 w-3/5" />
    </Busy>
  )
}

/** A short form: two fields, a choice and its buttons. */
export function FormSkeleton({ label = 'Loading' }: { label?: string }) {
  return (
    <Busy label={label} className="auth-fields">
      {['w-32', 'w-16'].map((w) => (
        <div key={w} className="grid gap-1">
          <span className="flex h-5 items-center">
            <Skeleton shape="text" className={`h-3.5 ${w}`} />
          </span>
          <Skeleton className="h-9 w-full rounded-lg" />
        </div>
      ))}
      <Skeleton shape="text" className="h-10 w-full" />
      <div className="stack">
        <Skeleton className="h-9 w-full rounded-lg" />
        <Skeleton className="h-9 w-full rounded-lg" />
      </div>
    </Busy>
  )
}

function SectionSkeleton({ title = 'w-20', children }: { title?: string; children: React.ReactNode }) {
  return (
    <div className="section">
      <div className="section-head">
        <Skeleton shape="text" className={`h-5 ${title}`} />
      </div>
      {children}
    </div>
  )
}

/** The overview's report: the braced total, its story, the chart and
 * the first list. */
export function ReportSkeleton() {
  const heights = [45, 70, 60, 85, 50, 20, 30]
  return (
    <Busy label="Loading this period">
      <div className="ov-hero">
        <Skeleton className="h-24 w-72 max-w-full rounded-2xl" />
        <Skeleton shape="text" className="h-6 w-56" />
        <Skeleton shape="text" className="h-4 w-64" />
      </div>
      <div className="flex h-44 items-end justify-around gap-3">
        {heights.map((h) => (
          <Skeleton key={h} className="w-11 rounded-md" style={{ height: `${h}%` }} />
        ))}
      </div>
      <SectionSkeleton>
        <RowsSkeleton rows={5} />
      </SectionSkeleton>
    </Busy>
  )
}

/** The strip about today, at the top of the overview. */
export function TodaySkeleton() {
  return (
    <Busy label="Loading today" className="today">
      <Skeleton className="h-3.5 w-full rounded-md" />
      <div className="daybar-ticks" />
      <div className="today-facts">
        <span className="flex h-[1lh] w-80 max-w-full items-center">
          <Skeleton shape="text" className="h-4 w-full" />
        </span>
      </div>
    </Busy>
  )
}

/** The progress page: the level, the three gauges and the first list. */
export function ProgressSkeleton() {
  return (
    <Busy label="Loading your progress">
      <div className="pr-level">
        <Skeleton className="h-14 w-48 rounded-2xl" />
        <Skeleton className="h-1 w-72 max-w-full" />
        <Skeleton shape="text" className="h-3.5 w-40" />
      </div>
      <div className="gauges">
        {[0, 1, 2].map((i) => (
          <div key={i} className="gauge">
            <Skeleton shape="circle" className="size-14" />
            <div className="flex flex-col gap-2">
              <Skeleton shape="text" className="h-3 w-20" />
              <Skeleton shape="text" className="h-3 w-24" />
            </div>
          </div>
        ))}
      </div>
      <SectionSkeleton>
        <RowsSkeleton rows={4} />
      </SectionSkeleton>
    </Busy>
  )
}
