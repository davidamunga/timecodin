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
import { useState } from 'react'
import { InputBase } from '@/components/base/input/input'
import { Pagination } from '@/components/base/pagination/pagination'
import { Table, TableBody, TableCell, TableColumn, TableHeader, TableRow } from '@/components/base/table/table'
import { ChevronSortDown } from '@/components/foundations/icons/chevrons'
import { cx } from '@/utils/cx'

const PAGE = 8

type Props<Row> = {
  data: Row[]
  columns: ColumnDef<Row>[]
  /** What one row is, as in "Search projects". */
  noun: string
  plural?: string
  label: string
  sortBy: string
  widths: Record<string, string>
  /** Columns whose name sits at the end, over its figures. */
  figures?: string[]
  className?: string
}

/** Named rows to search, sort by any column and page through. Built from
 * BoardUI's table, search field and pagination. */
export function DataTable<Row extends { name: string }>({
  data,
  columns,
  noun,
  plural = `${noun}s`,
  label,
  sortBy,
  widths,
  figures = [],
  className,
}: Props<Row>) {
  const [sorting, setSorting] = useState<SortingState>([{ id: sortBy, desc: true }])
  const [query, setQuery] = useState('')
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: PAGE })
  const table = useReactTable({
    data,
    columns,
    state: { sorting, globalFilter: query, pagination },
    onSortingChange: setSorting,
    onPaginationChange: setPagination,
    globalFilterFn: (row, _id, q: string) => row.original.name.toLowerCase().includes(q.trim().toLowerCase()),
    // The table refuses a row whose id changes, so rows go by name, not position.
    getRowId: (r) => r.name,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    autoResetPageIndex: false,
  })
  const pages = table.getPageCount()

  return (
    <div className="flex flex-col gap-2">
      {data.length > PAGE && (
        <InputBase
          aria-label={`Search ${plural}`}
          placeholder={`Search ${plural}`}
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
        <Table aria-label={label} size="sm" selectionMode="none" className={className}>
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
                      figures.includes(h.id) && 'ms-auto', // over its figures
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
                No {noun} matches “{query}”.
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
