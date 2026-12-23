import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { Agent } from '../../components/tech-logo'
import { money, tokens } from '../../lib/agents'
import type { AgentGroup, AgentReport } from '../../lib/api'
import { duration } from '../../lib/format'

const NO_PROJECT = '(no project)'
const cost = (n: number) => (n > 0 ? money(n) : '—')

function AgentTable({ columns, children }: { columns: string[]; children: ReactNode }) {
  return (
    <table className="compare-table agent-table">
      <thead>
        <tr>
          {columns.map((c) => (
            <th key={c} scope="col">
              {c}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>{children}</tbody>
    </table>
  )
}

export function PeopleTable({ members }: { members: NonNullable<AgentReport['members']> }) {
  return (
    <AgentTable columns={['Name', 'Agents', 'Own time', 'Prompts', 'Cost']}>
      {members.map((m) => (
        <tr key={m.username}>
          <th scope="row">
            {m.username}
            {m.hidden && <small className="muted"> · only you see this row</small>}
          </th>
          <td className="num">{duration(m.agent_seconds)}</td>
          <td className="num">{duration(m.you_seconds)}</td>
          <td className="num">{m.turns}</td>
          <td className="num">{cost(m.cost)}</td>
        </tr>
      ))}
    </AgentTable>
  )
}

/** Projects, with the time people spent on each beside the agents'. */
export function ProjectTable({ rows, org, team }: { rows: AgentGroup[]; org: string; team: boolean }) {
  return (
    <AgentTable columns={['Name', 'Agents', team ? 'People' : 'You', 'Prompts', 'Cost']}>
      {rows.map((g) => {
        const own = g.you_seconds ?? 0
        return (
          <tr key={g.name}>
            <th scope="row">
              {g.name === NO_PROJECT ? (
                g.name
              ) : (
                <Link to="/o/$org/projects/$project" params={{ org, project: g.name }}>
                  {g.name}
                </Link>
              )}
            </th>
            <td className="num">{duration(g.agent_seconds)}</td>
            <td className="num">
              {duration(own)}
              {own > 0 && (
                <small className="muted">
                  {' '}
                  · {Math.round((g.agent_seconds / (g.agent_seconds + own)) * 100)}% agent
                </small>
              )}
            </td>
            <td className="num">{g.turns}</td>
            <td className="num">{cost(g.cost)}</td>
          </tr>
        )
      })}
    </AgentTable>
  )
}

export function AgentsTable({ rows }: { rows: AgentGroup[] }) {
  return (
    <AgentTable columns={['Name', 'Agents', 'Prompts', 'Cost']}>
      {rows.map((g) => (
        <tr key={g.name}>
          <th scope="row">
            <Agent name={g.name} />
          </th>
          <td className="num">{duration(g.agent_seconds)}</td>
          <td className="num">{g.turns}</td>
          <td className="num">{cost(g.cost)}</td>
        </tr>
      ))}
    </AgentTable>
  )
}

export function ModelsTable({ models }: { models: AgentReport['models'] }) {
  return (
    <AgentTable columns={['Model', 'In', 'Out', 'Cache', 'Cost']}>
      {models.map((m) => (
        <tr key={m.name}>
          <th scope="row">
            <Agent name={m.name} />
          </th>
          <td className="num">{tokens(m.input)}</td>
          <td className="num">{tokens(m.output)}</td>
          <td className="num">{tokens(m.cache_read + m.cache_write)}</td>
          <td className="num">{m.priced ? money(m.cost) : <span className="muted">no price</span>}</td>
        </tr>
      ))}
    </AgentTable>
  )
}
