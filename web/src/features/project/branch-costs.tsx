import type { ColumnDef } from '@tanstack/react-table'
import { useMemo } from 'react'
import { DataTable } from '../../components/data-table'
import { SectionHead } from '../../components/masthead'
import { Hint } from '../../components/ui/hint'
import { money, spendNote } from '../../lib/agents'
import type { BranchWork } from '../../lib/api'
import { duration } from '../../lib/format'

const time = (seconds: number) =>
  seconds > 0 ? (
    <span className="num whitespace-nowrap">{duration(seconds)}</span>
  ) : (
    <span className="text-text-tertiary">—</span>
  )

/** What each branch took: the time people coded, the time their agents worked, and what that cost. */
export function BranchCosts({ work, personal }: { work: BranchWork[]; personal: boolean }) {
  const columns = useMemo<ColumnDef<BranchWork>[]>(
    () => [
      {
        id: 'name',
        accessorKey: 'name',
        header: 'Branch',
        cell: ({ row }) => (
          <span className="block max-w-[8.5rem] truncate sm:max-w-[17rem]" title={row.original.name}>
            {row.original.name}
          </span>
        ),
      },
      // Beside the name, so a small phone shows it without scrolling.
      {
        id: 'cost',
        accessorKey: 'cost',
        header: 'AI spend',
        sortDescFirst: true,
        cell: ({ row }) =>
          row.original.cost > 0 ? (
            <span className="num">{money(row.original.cost)}</span>
          ) : (
            <span className="text-text-tertiary">—</span>
          ),
      },
      {
        id: 'you',
        accessorKey: 'you_seconds',
        header: personal ? 'You' : 'People',
        sortDescFirst: true,
        cell: ({ row }) => time(row.original.you_seconds),
      },
      {
        id: 'agents',
        accessorKey: 'agent_seconds',
        header: 'Agents',
        sortDescFirst: true,
        cell: ({ row }) => time(row.original.agent_seconds),
      },
    ],
    [personal],
  )
  const unpriced = work.reduce((n, b) => n + b.unpriced_tokens, 0)
  const how = `A prompt counts toward the branch it finished on. If that is main, it counts toward the one it started on. AI spend: ${spendNote(unpriced)}`

  return (
    <section className="section">
      <SectionHead
        title="Branches"
        aside={
          <span className="muted small">
            <Hint text={how}>what each one took</Hint>
          </span>
        }
      />
      <DataTable
        data={work}
        columns={columns}
        noun="branch"
        plural="branches"
        label="Branches"
        sortBy="cost"
        widths={{ name: 'w-[37%]', cost: 'w-[21%]', you: 'w-[21%]', agents: 'w-[21%]' }}
      />
    </section>
  )
}
