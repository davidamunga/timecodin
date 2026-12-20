import { useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useHotkey } from '@tanstack/react-hotkeys'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { Masthead, SectionHead } from '../components/Masthead'
import { api, rangeEndingToday, type AgentGroup, type AgentReport, type AgentTurn } from '../lib/api'
import { duration, hoursMinutes, label } from '../lib/format'
import { useOrg } from './o.$org'
import { RowsSkeleton } from '../components/Loading'

export const Route = createFileRoute('/o/$org/agents')({ component: Agents })

const RANGES = ['7', '30', '90'] as const
type Range = (typeof RANGES)[number]

export function money(n: number) {
  if (n <= 0) return '$0'
  if (n < 0.01) return '<$0.01'
  return n >= 100 ? `$${Math.round(n).toLocaleString()}` : `$${n.toFixed(2)}`
}

export function tokens(n: number) {
  if (n >= 1e9) return `${(n / 1e9).toFixed(1)}B`
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)}M`
  if (n >= 1e3) return `${Math.round(n / 1e3)}k`
  return String(n)
}

const pct = (part: number, whole: number) => (whole > 0 ? Math.round((part / whole) * 100) : 0)

function Agents() {
  const org = useOrg()
  const [range, setRange] = useState<Range>('7')
  const [offset, setOffset] = useState(0)
  const [whose, setWhose] = useState<'team' | 'me'>('team')
  const team = !org.personal && whose === 'team'
  const n = Number(range)
  const cur = rangeEndingToday(n, offset * n)
  const q = useQuery({
    queryKey: team ? ['agents', org.slug, cur.start, cur.end] : ['agents', cur.start, cur.end],
    queryFn: () => (team ? api.orgAgents(org.slug, cur.start, cur.end) : api.agents(cur.start, cur.end)),
    placeholderData: keepPreviousData,
    refetchInterval: offset === 0 ? 60_000 : false,
  })
  const pick = (r: Range) => (setRange(r), setOffset(0))
  useHotkey('1', () => pick('7'))
  useHotkey('2', () => pick('30'))
  useHotkey('3', () => pick('90'))
  useHotkey('[', () => setOffset((o) => o + 1))
  useHotkey(']', () => setOffset((o) => Math.max(0, o - 1)))

  const r = q.data
  const empty = r && r.totals.turns === 0 && r.totals.tokens === 0

  return (
    <div className="page">
      <Masthead crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Agents' }]} title="Agents">
        {r ? label.range(r.start, r.end) : ' '} ·{' '}
        {!team
          ? 'What your coding agents did, next to what you did. Only you see this.'
          : r?.scope === 'self'
            ? `${org.name} keeps member stats to admins, so this is only you.`
            : `Everyone’s coding agents in ${org.name}, next to their own time. Prompt by prompt detail stays with each person.`}
      </Masthead>

      <div className="hero" style={{ marginBottom: '2rem' }}>
        {!org.personal && (
          <SegmentedControl aria-label="Whose agents" value={whose} onValueChange={(v) => v && setWhose(v as 'team' | 'me')} className="segmented" style={{ marginBottom: '0.75rem' }}>
            <SegmentedControlIndicator />
            <SegmentedControlItem value="team">Team</SegmentedControlItem>
            <SegmentedControlItem value="me">Just me</SegmentedControlItem>
          </SegmentedControl>
        )}
        <div className="row-actions">
          <button type="button" className="btn btn-quiet btn-sm" onClick={() => setOffset((o) => o + 1)} aria-label="Earlier period">
            ←
          </button>
          <SegmentedControl aria-label="Period" value={range} onValueChange={(v) => v && pick(v as Range)} className="segmented">
            <SegmentedControlIndicator />
            {RANGES.map((x) => (
              <SegmentedControlItem key={x} value={x}>
                {x} days
              </SegmentedControlItem>
            ))}
          </SegmentedControl>
          <button
            type="button"
            className="btn btn-quiet btn-sm"
            onClick={() => setOffset((o) => Math.max(0, o - 1))}
            disabled={offset === 0}
            aria-label="Later period"
          >
            →
          </button>
        </div>
      </div>

      {q.isError ? (
        <p role="alert" className="field-error" style={{ textAlign: 'center' }}>
          Couldn’t load agent activity. {(q.error as Error).message}
        </p>
      ) : !r ? (
        <RowsSkeleton rows={6} label="Loading agent activity" />
      ) : (
        <>
          {r.live.length > 0 && <Live turns={r.live} />}
          {empty ? (
            <p className="empty-note">No agent activity in this period{offset === 0 ? '. Connect an agent below, then send it a prompt.' : '.'}</p>
          ) : (
            <Report r={r} slug={org.slug} team={team} />
          )}
          <Connect open={!!empty && offset === 0} />
        </>
      )}
    </div>
  )
}

function Live({ turns }: { turns: AgentTurn[] }) {
  return (
    <ul className="agent-live" aria-label="Working now">
      {turns.map((t, i) => (
        <li key={i}>
          <span className="live-dot" aria-hidden />
          <b>{t.agent}</b> is working on {t.project || 'a project'}
          {t.branch && <span className="muted"> · {t.branch}</span>}
          <span className="muted num"> · {duration(t.seconds)} so far</span>
        </li>
      ))}
    </ul>
  )
}

function Report({ r, slug, team }: { r: AgentReport; slug: string; team: boolean }) {
  const t = r.totals
  const { h, m } = hoursMinutes(t.agent_seconds)
  const youOnly = Math.max(0, t.you_seconds - t.alongside_seconds)
  const agentOnly = Math.max(0, t.agent_seconds - t.alongside_seconds)
  const span = youOnly + t.alongside_seconds + agentOnly
  const parallel = t.agent_seconds > 0 ? t.session_seconds / t.agent_seconds : 0

  return (
    <>
      <section className="hero" aria-label="Summary">
        <p className="score num" aria-label={`${duration(t.agent_seconds)} of agent time`}>
          {h}
          <small>h</small>
          {String(m).padStart(2, '0')}
          <small>m</small>
        </p>
        <p className="muted">
          agent time, against {duration(t.you_seconds)} of {team ? 'people’s own' : 'yours'}
        </p>
      </section>

      <section className="lanes" aria-label="How your time and the agents’ time overlapped">
        <div className="lanes-bar" role="img" aria-label={`You alone ${duration(youOnly)}, together ${duration(t.alongside_seconds)}, agents alone ${duration(agentOnly)}`}>
          {span > 0 && (
            <>
              <span className="lane-you" style={{ flexGrow: youOnly }} />
              <span className="lane-both" style={{ flexGrow: t.alongside_seconds }} />
              <span className="lane-agent" style={{ flexGrow: agentOnly }} />
            </>
          )}
        </div>
        <dl className="lanes-key">
          <div>
            <dt><i className="lane-you" />{team ? 'People alone' : 'You alone'}</dt>
            <dd className="num">{duration(youOnly)}</dd>
          </div>
          <div>
            <dt><i className="lane-both" />Together</dt>
            <dd className="num">{duration(t.alongside_seconds)}</dd>
          </div>
          <div>
            <dt><i className="lane-agent" />Agents alone</dt>
            <dd className="num">{duration(agentOnly)}</dd>
          </div>
        </dl>
      </section>

      <dl className="stats">
        <div>
          <dt>Prompts</dt>
          <dd className="num">
            {t.turns.toLocaleString()}
            <small>{t.turns > 0 ? `${duration(t.session_seconds / t.turns)} each` : ' '}</small>
          </dd>
        </div>
        <div>
          <dt>{team ? 'People' : 'Parallel'}</dt>
          <dd className="num">
            {team ? (r.members ?? []).filter((m) => m.turns > 0).length : parallel > 0 ? `${parallel.toFixed(1)}×` : '—'}
            <small>{team ? 'used an agent' : 'sessions at once'}</small>
          </dd>
        </div>
        <div>
          <dt>API cost</dt>
          <dd className="num" title="What the tokens would cost at list API prices. On a subscription you pay a flat fee instead.">
            {money(t.cost)}
            <small>{t.unpriced_tokens > 0 ? `+ ${tokens(t.unpriced_tokens)} unpriced` : 'at list prices'}</small>
          </dd>
        </div>
        <div>
          <dt>Tokens</dt>
          <dd className="num">
            {tokens(t.tokens)}
            <small>{t.tools.toLocaleString()} tool calls</small>
          </dd>
        </div>
      </dl>

      <section className="section">
        <SectionHead title="By day" aside={<span className="muted small">{team ? 'people' : 'you'} · agents</span>} />
        <DayLanes days={r.days} />
      </section>

      <section className="section">
        <SectionHead title="Hours the agents ran" />
        <HourStrip hours={r.hours} />
      </section>

      {team && r.members && r.members.length > 0 && (
        <section className="section">
          <SectionHead title="People" aside={<span className="muted small">alphabetical, not a ranking</span>} />
          <table className="compare-table agent-table">
            <thead>
              <tr>
                <th scope="col">Name</th>
                <th scope="col">Agents</th>
                <th scope="col">Own time</th>
                <th scope="col">Prompts</th>
                <th scope="col">Cost</th>
              </tr>
            </thead>
            <tbody>
              {r.members.map((m) => (
                <tr key={m.username}>
                  <th scope="row">
                    {m.username}
                    {m.hidden && <small className="muted"> · only you see this row</small>}
                  </th>
                  <td className="num">{duration(m.agent_seconds)}</td>
                  <td className="num">{duration(m.you_seconds)}</td>
                  <td className="num">{m.turns}</td>
                  <td className="num">{m.cost > 0 ? money(m.cost) : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}

      <section className="section">
        <SectionHead title="Projects" />
        <GroupTable rows={r.projects} withYou youLabel={team ? 'People' : 'You'} slug={slug} />
      </section>

      {r.agents.length > 1 && (
        <section className="section">
          <SectionHead title="Agents" />
          <GroupTable rows={r.agents} />
        </section>
      )}

      {r.models.length > 0 && (
        <section className="section">
          <SectionHead title="Models" aside={<span className="muted small">tokens in · out · cache</span>} />
          <table className="compare-table agent-table">
            <thead>
              <tr>
                <th scope="col">Model</th>
                <th scope="col">In</th>
                <th scope="col">Out</th>
                <th scope="col">Cache</th>
                <th scope="col">Cost</th>
              </tr>
            </thead>
            <tbody>
              {r.models.map((m) => (
                <tr key={m.name}>
                  <th scope="row">{m.name}</th>
                  <td className="num">{tokens(m.input)}</td>
                  <td className="num">{tokens(m.output)}</td>
                  <td className="num">{tokens(m.cache_read + m.cache_write)}</td>
                  <td className="num">{m.priced ? money(m.cost) : <span className="muted">no price</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}

      {r.recent.length > 0 && (
        <section className="section">
          <SectionHead title={team ? 'Your recent prompts' : 'Recent prompts'} />
          <ol className="agent-turns">
            {r.recent.map((x, i) => (
              <li key={i}>
                <span className="muted num">{new Date(x.start * 1000).toLocaleString(undefined, { weekday: 'short', hour: '2-digit', minute: '2-digit' })}</span>
                <span className="agent-turn-what">
                  {x.project || '(no project)'}
                  {x.branch && <span className="muted"> · {x.branch}</span>}
                  {r.agents.length > 1 && <span className="muted"> · {x.agent}</span>}
                </span>
                <span className="num">{x.open ? 'running' : duration(x.seconds)}</span>
                <span className="muted num">{x.tools} tools</span>
                <span className="num">{x.cost > 0 ? money(x.cost) : '—'}</span>
              </li>
            ))}
          </ol>
          {t.longest_turn > 0 && <p className="muted small" style={{ textAlign: 'center' }}>Longest run without you: {duration(t.longest_turn)}.</p>}
        </section>
      )}
    </>
  )
}

function DayLanes({ days }: { days: AgentReport['days'] }) {
  const top = Math.max(1, ...days.map((d) => Math.max(d.you_seconds, d.agent_seconds)))
  const dense = days.length > 31
  return (
    <div className={`day-lanes${dense ? ' dense' : ''}`} role="list">
      {days.map((d) => (
        <div
          key={d.date}
          role="listitem"
          className="day-lane"
          title={`${label.weekdayDay(d.date)}: you ${duration(d.you_seconds)}, agents ${duration(d.agent_seconds)} (${duration(d.alongside_seconds)} together), ${d.turns} prompts${d.cost > 0 ? `, ${money(d.cost)}` : ''}`}
        >
          <div className="day-lane-bars">
            <span className="lane-you" style={{ height: `${(d.you_seconds / top) * 100}%` }} />
            <span className="lane-agent" style={{ height: `${(d.agent_seconds / top) * 100}%` }} />
          </div>
          {!dense && <span className="day-lane-label">{label.weekdayDay(d.date).split(' ')[0]}</span>}
        </div>
      ))}
    </div>
  )
}

function HourStrip({ hours }: { hours: number[] }) {
  const top = Math.max(1, ...hours)
  return (
    <div className="hour-strip">
      {hours.map((s, h) => (
        <span key={h} title={`${String(h).padStart(2, '0')}:00 · ${duration(s)}`} style={{ opacity: s > 0 ? 0.15 + 0.85 * (s / top) : 0.06 }} />
      ))}
      <div className="hour-strip-axis muted small" aria-hidden>
        <span>00</span>
        <span>06</span>
        <span>12</span>
        <span>18</span>
        <span>24</span>
      </div>
    </div>
  )
}

function GroupTable({ rows, withYou, youLabel = 'You', slug }: { rows: AgentGroup[]; withYou?: boolean; youLabel?: string; slug?: string }) {
  return (
    <table className="compare-table agent-table">
      <thead>
        <tr>
          <th scope="col">Name</th>
          <th scope="col">Agents</th>
          {withYou && <th scope="col">{youLabel}</th>}
          <th scope="col">Prompts</th>
          <th scope="col">Cost</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((g) => (
          <tr key={g.name}>
            <th scope="row">
              {slug && g.name !== '(no project)' ? (
                <Link to="/o/$org/projects/$project" params={{ org: slug, project: g.name }}>
                  {g.name}
                </Link>
              ) : (
                g.name
              )}
            </th>
            <td className="num">{duration(g.agent_seconds)}</td>
            {withYou && (
              <td className="num">
                {duration(g.you_seconds ?? 0)}
                {(g.you_seconds ?? 0) > 0 && <small className="muted"> · {pct(g.agent_seconds, g.agent_seconds + (g.you_seconds ?? 0))}% agent</small>}
              </td>
            )}
            <td className="num">{g.turns}</td>
            <td className="num">{g.cost > 0 ? money(g.cost) : '—'}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Connect({ open }: { open: boolean }) {
  return (
    <details className="section agent-connect" open={open}>
      <summary>Connect an agent</summary>
      <p>
        TimeCodin uses the server address and API key your editor plugin already reads from <code>~/.wakatime.cfg</code>. Only times,
        the project, the branch and token counts are sent, never your prompts or code.
      </p>
      <h3>Claude Code</h3>
      <p>Run this once. It adds three hooks to <code>~/.claude/settings.json</code> and keeps a backup of the old file.</p>
      <pre>
        <code>timecodin agent install</code>
      </pre>
      <p>
        <code>timecodin agent status</code> shows what is set up and anything that went wrong; <code>timecodin agent uninstall</code> takes
        the hooks out again.
      </p>
      <h3>Other agents</h3>
      <p>
        Any agent with hooks can call <code>timecodin hook &lt;name&gt;</code> with JSON on stdin: a <code>session_id</code>, a{' '}
        <code>hook_event_name</code> of <code>prompt</code>, <code>stop</code> or <code>end</code>, and the <code>cwd</code>. Or post
        events yourself to <code>/api/v1/users/current/agent-events</code>.
      </p>
    </details>
  )
}
