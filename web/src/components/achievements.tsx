import type { Achievement, Level } from '../lib/api'
import { duration, label, plural } from '../lib/format'
import { ProgressBar } from './ui/progress-bar'

/** "50h" for a step, where duration() would add "0m". */
const stepText = (a: Achievement, target: number) =>
  a.unit === 'seconds' ? `${(target / 3600).toLocaleString()}h` : target.toLocaleString()

const valueText = (a: Achievement) =>
  a.unit === 'seconds' ? duration(a.value) : a.unit === 'days' ? plural(a.value, 'day') : a.value.toLocaleString()

export function LevelBar({ level: l, isNew }: { level: Level; isNew?: boolean }) {
  return (
    <div className="level">
      <div className="ms-row">
        <span className="level-name">
          Level {l.level}
          {isNew && <span className="move-new small"> New</span>}
        </span>
        <span className="num small muted">
          {(l.next - l.points).toLocaleString()} points to level {l.level + 1}
        </span>
      </div>
      <ProgressBar label={`Progress to level ${l.level + 1}`} value={l.points - l.from} max={l.next - l.from} />
    </div>
  )
}

/** Each achievement with its steps: the ones reached are filled in. */
export function AchievementList({ items }: { items: Achievement[] }) {
  return (
    <ul className="achievements">
      {items.map((a) => (
        <li key={a.key}>
          <div>
            <h3>{a.label}</h3>
            <p className="row-sub">{a.about}</p>
          </div>
          <span className="num achievement-value">{valueText(a)}</span>
          <ol className="steps" aria-label={`Steps for ${a.label}`}>
            {a.steps.map((s) => (
              <li
                key={s.target}
                data-reached={s.date ? true : undefined}
                title={s.date ? `Reached ${label.full(s.date)}` : undefined}
              >
                {stepText(a, s.target)}
                <span className="sr-only">{s.date ? `, reached ${label.full(s.date)}` : ', not yet'}</span>
              </li>
            ))}
          </ol>
        </li>
      ))}
    </ul>
  )
}
