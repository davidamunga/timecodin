import { parseDate } from '@internationalized/date'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { Button } from '@/components/base/buttons/button'
import { DateRangePicker } from '@/components/base/date-picker/date-range-picker'
import { type PeriodState, RANGES, type Range } from '../../hooks/use-period'
import { MAX_DAYS } from '../../lib/period'
import { type Segment, Segmented } from './segmented'

const DAYS: Segment<Range>[] = RANGES.map((r, i) => ({
  value: r,
  shortcut: String(i + 1),
  label: (
    <>
      {r}
      <span className="ov-unit-long"> days</span>
      <span className="ov-unit-short">d</span>
    </>
  ),
}))
const WITH_CUSTOM: Segment<Range>[] = [...DAYS, { value: 'custom', label: 'Custom' }]

/** Earlier, how long, later. */
export function PeriodControls({ period: p, custom }: { period: PeriodState; custom?: boolean }) {
  return (
    <div className="row-actions">
      <Button
        variant="secondary"
        size="small"
        iconOnly
        leadingIcon={ChevronLeft}
        onClick={p.earlier}
        disabled={p.isCustom}
        aria-label="Earlier period"
        aria-keyshortcuts="["
      />
      <Segmented label="Period" value={p.range} onChange={p.pick} options={custom || p.isCustom ? WITH_CUSTOM : DAYS} />
      <Button
        variant="secondary"
        size="small"
        iconOnly
        leadingIcon={ChevronRight}
        onClick={p.later}
        disabled={p.isCurrent}
        aria-label="Later period"
        aria-keyshortcuts="]"
      />
    </div>
  )
}

/** The two dates of a period picked by hand. */
export function CustomPeriod({ period: p }: { period: PeriodState }) {
  if (!p.isCustom) return null
  return (
    <div className="range-pick">
      <DateRangePicker
        aria-label="Custom period"
        value={{ start: parseDate(p.period.start), end: parseDate(p.period.end) }}
        maxValue={parseDate(p.today)}
        maxDays={MAX_DAYS}
        onChange={(v) => v && p.setCustom({ start: v.start.toString(), end: v.end.toString() })}
      />
    </div>
  )
}
