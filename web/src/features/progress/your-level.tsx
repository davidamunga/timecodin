import { useQuery } from '@tanstack/react-query'
import { AchievementList } from '../../components/achievements'
import { SectionHead } from '../../components/masthead'
import { ProgressBar } from '../../components/ui/progress-bar'
import { useMoment } from '../../hooks/use-moment'
import type { Achievement, Level } from '../../lib/api'
import { meQuery } from '../../lib/queries'

/** Your level as the page's main figure, marked once when it is a new one. */
export function YourLevel({ level: l }: { level: Level }) {
  const { data: me } = useQuery(meQuery)
  const { ref, moment } = useMoment(
    `level.${me?.username ?? ''}`,
    String(l.level),
    (last) => last !== null && Number(last) < l.level,
  )
  return (
    <section className="pr-level level-mine" aria-label="Level" ref={ref} data-moment={moment}>
      <h1 className="num">
        Level {l.level}
        {moment && <span className="move-new small"> New</span>}
      </h1>
      <ProgressBar label={`Progress to level ${l.level + 1}`} value={l.points - l.from} max={l.next - l.from} />
      <p className="num small muted">
        {(l.next - l.points).toLocaleString()} points to level {l.level + 1}
      </p>
    </section>
  )
}

/** Each achievement with its steps, and what earns points. */
export function Achievements({ items }: { items: Achievement[] }) {
  const steps = items.flatMap((a) => a.steps)
  return (
    <section className="section" aria-label="Achievements">
      <SectionHead
        title="Achievements"
        aside={
          <span className="muted small num">
            {steps.filter((s) => s.date).length} of {steps.length}
          </span>
        }
      />
      <AchievementList items={items} />
      <p className="muted small level-how">
        An hour earns 10 points, for up to 8 hours a day. Each day coded earns 10, and each focus session 5, for up to 4
        a day.
      </p>
    </section>
  )
}
