import { useMemo, useState } from 'react'
import { DailyChart } from '../../components/daily-chart'
import { LinesSkeleton } from '../../components/loading'
import { type Segment, Segmented } from '../../components/ui/segmented'
import type { Insights, Spend, Summaries } from '../../lib/api'
import { projectColors, rankSegments } from '../../lib/colors'
import { DayBars } from './day-bars'
import { ProjectStream } from './stream'
import { WeekTimeline } from './week-timeline'

type View = 'days' | 'projects' | 'flow' | 'week'

/** The period's time drawn one of several ways. Offers only the ones there
 * is something to draw in. */
export function TimeViews({
  s,
  long,
  insights,
  spend,
}: {
  s: Summaries
  long?: Summaries
  insights?: Insights
  spend?: Spend
}) {
  const [view, setView] = useState<View>('days')
  const colors = useMemo(() => projectColors(rankSegments(insights?.week.flatMap((d) => d.segments) ?? [])), [insights])
  // Offered until it is known that there is nothing to draw.
  const flow = !long || long.data.some((d) => d.total_seconds > 0)
  const week = !insights || insights.week.some((d) => d.seconds > 0)
  const views: Segment<View>[] = [
    { value: 'days', label: s.data.length <= 31 ? 'By day' : 'By week' },
    { value: 'projects', label: 'By project' },
    ...(flow ? [{ value: 'flow' as const, label: '90-day flow' }] : []),
    ...(week ? [{ value: 'week' as const, label: 'Your week' }] : []),
  ]
  const shown = views.some((v) => v.value === view) ? view : 'days'
  return (
    <section className="ov-time" aria-label="Time">
      {shown === 'days' && <DayBars days={s.data} spend={spend} />}
      {shown === 'projects' && <DailyChart days={s.data} />}
      {shown === 'flow' && (long ? <ProjectStream s={long} bare /> : <LinesSkeleton label="Loading 90 days" />)}
      {shown === 'week' &&
        (insights ? (
          <WeekTimeline week={insights.week} frozen={insights.streak.frozen} colors={colors} />
        ) : (
          <LinesSkeleton label="Loading your week" />
        ))}
      <Segmented label="Chart" value={shown} onChange={setView} options={views} />
    </section>
  )
}
