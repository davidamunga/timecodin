import { useQuery } from '@tanstack/react-query'
import { AchievementList, LevelBar } from '../../components/achievements'
import { SectionHead } from '../../components/masthead'
import { useMoment } from '../../hooks/use-moment'
import type { Level } from '../../lib/api'
import { insightsQuery, meQuery } from '../../lib/queries'

/** Your level, what earns points, and your achievements. */
export function YourLevel() {
  const q = useQuery(insightsQuery)
  if (!q.data) return null
  const { level, achievements } = q.data
  const steps = achievements.flatMap((a) => a.steps)
  return (
    <section className="section" aria-label="Level and achievements">
      <SectionHead
        title="Level and achievements"
        aside={
          <span className="muted small num">
            {steps.filter((s) => s.date).length} of {steps.length}
          </span>
        }
      />
      <MyLevel level={level} />
      <p className="muted small level-how">
        An hour earns 10 points, for up to 8 hours a day. Each day coded earns 10, and each focus session 5, for up to 4
        a day.
      </p>
      <AchievementList items={achievements} />
    </section>
  )
}

/** Your own level, marked once when it is a new one. */
function MyLevel({ level }: { level: Level }) {
  const { data: me } = useQuery(meQuery)
  const { ref, moment } = useMoment(
    `level.${me?.username ?? ''}`,
    String(level.level),
    (last) => last !== null && Number(last) < level.level,
  )
  return (
    <div className="level-mine" ref={ref} data-moment={moment}>
      <LevelBar level={level} isNew={!!moment} />
    </div>
  )
}
