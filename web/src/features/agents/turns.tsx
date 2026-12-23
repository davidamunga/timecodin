import { Agent } from '../../components/tech-logo'
import { money } from '../../lib/agents'
import type { AgentTurn } from '../../lib/api'
import { duration } from '../../lib/format'

const when = new Intl.DateTimeFormat(undefined, { weekday: 'short', hour: '2-digit', minute: '2-digit' })

const turnKey = (t: AgentTurn) => [t.start, t.agent, t.project, t.branch, t.model].join(' ')

/** What agents are doing this minute. */
export function LiveTurns({ turns }: { turns: AgentTurn[] }) {
  if (!turns.length) return null
  return (
    <ul className="agent-live" aria-label="Working now">
      {turns.map((t) => (
        <li key={turnKey(t)}>
          <span className="live-dot" aria-hidden />
          <b>
            <Agent name={t.agent} />
          </b>{' '}
          is working on {t.project || 'a project'}
          {t.branch && <span className="muted"> · {t.branch}</span>}
          <span className="muted num"> · {duration(t.seconds)} so far</span>
        </li>
      ))}
    </ul>
  )
}

export function RecentTurns({
  turns,
  nameAgent,
  longest,
}: {
  turns: AgentTurn[]
  nameAgent: boolean
  longest: number
}) {
  return (
    <>
      <ol className="agent-turns">
        {turns.map((t) => (
          <li key={turnKey(t)}>
            <span className="muted num">{when.format(t.start * 1000)}</span>
            <span className="agent-turn-what">
              {t.project || '(no project)'}
              {t.branch && <span className="muted"> · {t.branch}</span>}
              {nameAgent && <span className="muted"> · {t.agent}</span>}
            </span>
            <span className="num">{t.open ? 'running' : duration(t.seconds)}</span>
            <span className="muted num">{t.tools} tools</span>
            <span className="num">{t.cost > 0 ? money(t.cost) : '—'}</span>
          </li>
        ))}
      </ol>
      {longest > 0 && <p className="muted small text-center">Longest run without you: {duration(longest)}.</p>}
    </>
  )
}
