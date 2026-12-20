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
        <div key={i} className="flex items-center justify-between gap-4 border-b border-separator-border py-3 last:border-b-0">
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

function CardSkeleton({ title = 'w-20', children }: { title?: string; children: React.ReactNode }) {
  return (
    <div className="ov-card">
      <div className="ov-card-head">
        <Skeleton shape="text" className={`h-4 ${title}`} />
      </div>
      {children}
    </div>
  )
}

/** Bars rising from a baseline, for the time chart. */
function ChartSkeleton() {
  const heights = [45, 70, 60, 85, 50, 20, 30]
  return (
    <div className="flex h-48 items-end gap-3 pt-4">
      {heights.map((h, i) => (
        <Skeleton key={i} className="flex-1 rounded-md" style={{ height: `${h}%` }} />
      ))}
    </div>
  )
}

/** The whole report on the overview and project pages: headline, total,
 * facts, then the chart and list cards with the side rail. */
export function ReportSkeleton({ rail = true }: { rail?: boolean }) {
  return (
    <Busy label="Loading this period">
      <section className="ov-summary">
        <div className="ov-story flex flex-col gap-3">
          <Skeleton shape="text" className="h-9 w-[85%]" />
          <Skeleton shape="text" className="h-9 w-[55%]" />
          <Skeleton shape="text" className="mt-2 h-4 w-[70%]" />
        </div>
        <Skeleton shape="text" className="ov-total h-16 w-48 justify-self-end" />
        <div className="ov-facts grid grid-cols-2 gap-4 sm:grid-cols-4">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="flex flex-col gap-2">
              <Skeleton shape="text" className="h-3 w-20" />
              <Skeleton shape="text" className="h-5 w-16" />
            </div>
          ))}
        </div>
      </section>
      <div className={rail ? 'ov-main' : undefined}>
        <div className="ov-col">
          <CardSkeleton title="w-12">
            <ChartSkeleton />
          </CardSkeleton>
          <CardSkeleton title="w-16">
            <RowsSkeleton rows={5} />
          </CardSkeleton>
        </div>
        {rail && (
          <div className="ov-rail">
            <CardSkeleton title="w-24">
              <RowsSkeleton rows={4} />
            </CardSkeleton>
            <CardSkeleton title="w-16">
              <RowsSkeleton rows={3} />
            </CardSkeleton>
          </div>
        )}
      </div>
    </Busy>
  )
}

/** The "today" band at the top of the overview. */
export function NowSkeleton() {
  return (
    <Busy label="Loading today" className="now now-loading flex items-center gap-8">
      <div className="flex flex-1 flex-col gap-3">
        <Skeleton shape="text" className="h-4 w-32" />
        <Skeleton className="h-6 w-full rounded-md" />
        <Skeleton shape="text" className="h-3 w-40" />
      </div>
      <div className="hidden gap-8 sm:flex">
        {[0, 1, 2].map((i) => (
          <div key={i} className="flex items-center gap-3">
            <Skeleton shape="circle" className="size-10" />
            <div className="flex flex-col gap-2">
              <Skeleton shape="text" className="h-3 w-16" />
              <Skeleton shape="text" className="h-3 w-12" />
            </div>
          </div>
        ))}
      </div>
    </Busy>
  )
}
