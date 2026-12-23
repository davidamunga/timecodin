import { Link } from '@tanstack/react-router'
import type { ColumnDef } from '@tanstack/react-table'
import { useMemo } from 'react'
import { DataTable } from '../../components/data-table'
import { money } from '../../lib/agents'
import type { Lines, Spend, Summaries } from '../../lib/api'
import { duration, merge } from '../../lib/format'

type Row = { name: string; seconds: number; share: number; days: number; ai: number | null; cost: number }

/** Every project in the period: search, sort by any column, page through. */
export function ProjectsTable({ s, slug, lines, spend }: { s: Summaries; slug: string; lines?: Lines; spend?: Spend }) {
  const data = useMemo<Row[]>(() => {
    const total = s.cumulative_total.seconds || 1
    const days = new Map<string, number>()
    for (const d of s.data)
      for (const p of d.projects) if (p.total_seconds > 0) days.set(p.name, (days.get(p.name) ?? 0) + 1)
    const ai = new Map(
      (lines?.projects ?? []).map((p) => [p.name, p.ai + p.human > 0 ? p.ai / (p.ai + p.human) : null]),
    )
    return merge(s.data, (d) => d.projects).map((p) => ({
      name: p.name,
      seconds: p.total_seconds,
      share: p.total_seconds / total,
      days: days.get(p.name) ?? 0,
      ai: ai.get(p.name) ?? null,
      cost: spend?.projects[p.name] ?? 0,
    }))
  }, [s, lines, spend])
  const top = data[0]?.seconds || 1
  const withAi = data.some((r) => r.ai !== null)
  const withCost = data.some((r) => r.cost > 0)

  const columns = useMemo<ColumnDef<Row>[]>(
    () => [
      {
        id: 'name',
        accessorKey: 'name',
        header: 'Project',
        cell: ({ row }) =>
          row.original.name === 'Other' ? (
            <span className="text-text-secondary">Other</span>
          ) : (
            <Link
              to="/o/$org/projects/$project"
              params={{ org: slug, project: row.original.name }}
              className="ledger-link"
            >
              {row.original.name}
            </Link>
          ),
      },
      {
        id: 'seconds',
        accessorKey: 'seconds',
        header: 'Time',
        sortDescFirst: true,
        cell: ({ row }) => (
          <div className="flex min-w-0 items-center gap-3">
            <span className="time-track" aria-hidden>
              <i style={{ width: `${(row.original.seconds / top) * 100}%` }} />
            </span>
            <span className="num w-[5.5rem] shrink-0 text-end">{duration(row.original.seconds)}</span>
          </div>
        ),
      },
      {
        id: 'share',
        accessorKey: 'share',
        header: 'Share',
        sortDescFirst: true,
        cell: ({ getValue }) => (
          <span className="num text-text-secondary">{Math.round((getValue() as number) * 100)}%</span>
        ),
      },
      {
        id: 'days',
        accessorKey: 'days',
        header: 'Days',
        sortDescFirst: true,
        cell: ({ getValue }) => <span className="num">{getValue() as number}</span>,
      },
      ...(withAi
        ? [
            {
              id: 'ai',
              accessorFn: (r: Row) => r.ai ?? -1,
              header: 'AI written',
              sortDescFirst: true,
              cell: ({ row }: { row: { original: Row } }) =>
                row.original.ai === null ? (
                  <span className="text-text-tertiary">—</span>
                ) : (
                  <span className="num">{Math.round(row.original.ai * 100)}%</span>
                ),
            } satisfies ColumnDef<Row>,
          ]
        : []),
      ...(withCost
        ? [
            {
              id: 'cost',
              accessorKey: 'cost',
              header: 'AI spend',
              sortDescFirst: true,
              cell: ({ row }: { row: { original: Row } }) =>
                row.original.cost > 0 ? (
                  <span className="num">{money(row.original.cost)}</span>
                ) : (
                  <span className="text-text-tertiary">—</span>
                ),
            } satisfies ColumnDef<Row>,
          ]
        : []),
    ],
    [slug, top, withAi, withCost],
  )

  return (
    <DataTable
      data={data}
      columns={columns}
      noun="project"
      label="Projects"
      sortBy="seconds"
      figures={['seconds']}
      className="min-w-[560px]"
      widths={{
        name: 'w-[30%]',
        seconds: 'w-[34%]',
        share: 'w-[11%]',
        days: 'w-[11%]',
        ai: 'w-[14%]',
        cost: 'w-[13%]',
      }}
    />
  )
}
