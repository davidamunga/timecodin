import { Link } from '@tanstack/react-router'
import {
  type ColumnDef,
  flexRender,
  getCoreRowModel,
  getFilteredRowModel,
  getPaginationRowModel,
  getSortedRowModel,
  type SortingState,
  useReactTable,
} from '@tanstack/react-table'
import { Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { InputBase } from '@/components/base/input/input'
import { Pagination } from '@/components/base/pagination/pagination'
import { Table, TableBody, TableCell, TableColumn, TableHeader, TableRow } from '@/components/base/table/table'
import { ChevronSortDown } from '@/components/foundations/icons/chevrons'
import { cx } from '@/utils/cx'
import { money } from '../../lib/agents'
import type { Lines, Spend, Summaries } from '../../lib/api'
import { duration, merge } from '../../lib/format'

type Row = { name: string; seconds: number; share: number; days: number; ai: number | null; cost: number }

const PAGE = 8

/** Every project in the period: search, sort by any column, page through.
 * Built from BoardUI's table, search field and pagination. */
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

  const [sorting, setSorting] = useState<SortingState>([{ id: 'seconds', desc: true }])
  const [query, setQuery] = useState('')
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: PAGE })
  const table = useReactTable({
    data,
    columns,
    state: { sorting, globalFilter: query, pagination },
    onSortingChange: setSorting,
    onPaginationChange: setPagination,
    globalFilterFn: (row, _id, q: string) => row.original.name.toLowerCase().includes(q.trim().toLowerCase()),
    // The table refuses a row whose id changes, so rows go by project, not position.
    getRowId: (r) => r.name,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    autoResetPageIndex: false,
  })
  const widths: Record<string, string> = {
    name: 'w-[30%]',
    seconds: 'w-[34%]',
    share: 'w-[11%]',
    days: 'w-[11%]',
    ai: 'w-[14%]',
    cost: 'w-[13%]',
  }
  const pages = table.getPageCount()

  return (
    <div className="flex flex-col gap-2">
      {data.length > PAGE && (
        <InputBase
          aria-label="Search projects"
          placeholder="Search projects"
          leadingIcon={Search}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value)
            table.setPageIndex(0)
          }}
          fieldClassName="w-full rounded-full bg-background-secondary-default sm:w-[220px]"
          className="text-body-medium"
        />
      )}
      <div className="projects-table overflow-x-auto">
        <Table aria-label="Projects" size="sm" selectionMode="none" className="min-w-[560px]">
          <TableHeader>
            {table.getHeaderGroups()[0].headers.map((h) => {
              const dir = h.column.getIsSorted()
              return (
                <TableColumn key={h.id} id={h.id} isRowHeader={h.id === 'name'} className={widths[h.id]}>
                  <button
                    type="button"
                    onClick={h.column.getToggleSortingHandler()}
                    className={cx(
                      'flex cursor-pointer items-center gap-0.5 pointer-coarse:-my-1.5 pointer-coarse:min-h-11',
                      h.id === 'seconds' && 'ms-auto', // over its figures
                    )}
                  >
                    {flexRender(h.column.columnDef.header, h.getContext())}
                    <ChevronSortDown
                      className={cx(
                        'size-6 shrink-0 transition-[transform,color] duration-150',
                        dir === 'asc' && 'rotate-180',
                        dir ? 'text-text-secondary' : 'text-text-tertiary',
                      )}
                    />
                  </button>
                </TableColumn>
              )
            })}
          </TableHeader>
          <TableBody
            renderEmptyState={() => (
              <div className="flex h-24 items-center justify-center text-body-medium text-text-tertiary">
                No project matches “{query}”.
              </div>
            )}
          >
            {table.getRowModel().rows.map((row) => (
              <TableRow key={row.id} id={row.original.name}>
                {row.getVisibleCells().map((cell) => (
                  <TableCell key={cell.id} className={widths[cell.column.id]}>
                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      {pages > 1 && (
        <div className="border-t border-separator-border pt-3">
          <Pagination page={pagination.pageIndex + 1} totalPages={pages} onChange={(p) => table.setPageIndex(p - 1)} />
        </div>
      )}
    </div>
  )
}
