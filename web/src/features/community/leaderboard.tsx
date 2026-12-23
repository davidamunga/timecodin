import { useQuery } from '@tanstack/react-query'
import { useRef } from 'react'
import { Pagination } from '@/components/base/pagination/pagination'
import { RowsSkeleton } from '../../components/loading'
import { SectionHead } from '../../components/masthead'
import { LoadError } from '../../components/ui/feedback'
import { SelectField } from '../../components/ui/fields'
import { Segmented } from '../../components/ui/segmented'
import type { BoardDays } from '../../lib/api'
import { boardSlug } from '../../lib/board-address'
import type { BoardView } from '../../lib/board-search'
import { countryName } from '../../lib/countries'
import { plural } from '../../lib/format'
import { leaderboardQuery } from '../../lib/queries'
import { BoardLink } from './board-link'
import { Countries } from './countries'
import { FindPerson } from './find-person'
import { RankedRow, Ranking } from './ranking'

const ANY = 'any'
const PERIODS = [
  { value: '7', label: '7 days' },
  { value: '30', label: '30 days' },
] as const

type Props = {
  view: BoardView
  onView: (next: BoardView) => void
  /** Set inside the app, where links stay in it. */
  org?: string
}

/** Everyone who chose to be ranked, by period, country and language. */
export function Leaderboard({ view, onView, org }: Props) {
  const { days = 7, country, language, q: find } = view
  const q = useQuery(leaderboardQuery(view))
  const top = useRef<HTMLDivElement>(null)
  // Another board starts at its first page.
  const change = (next: Partial<BoardView>) => onView({ ...view, page: undefined, ...next })
  const place = { days: view.days, country, language }
  const b = q.data
  // What is picked stays on offer, even when nobody matches it.
  const codes = [...new Set([...(country ? [country] : []), ...(b?.countries.map((c) => c.code) ?? [])])]
  const languages = new Map((b?.languages ?? []).map((l) => [boardSlug(l), l]))
  if (language && !languages.has(language)) languages.set(language, b?.language || language)

  return (
    <>
      <div className="page-controls board-controls">
        <Segmented
          label="Period"
          value={String(days) as '7' | '30'}
          onChange={(v) => change({ days: v === '7' ? undefined : (Number(v) as BoardDays) })}
          options={PERIODS}
        />
        <SelectField
          label="Country"
          value={country ?? ANY}
          onChange={(v) => change({ country: v === ANY ? undefined : v })}
          options={[
            { value: ANY, label: 'Everywhere' },
            ...codes.map((c) => ({ value: c, label: countryName(c) })).sort((a, z) => a.label.localeCompare(z.label)),
          ]}
        />
        <SelectField
          label="Language"
          value={language ?? ANY}
          onChange={(v) => change({ language: v === ANY ? undefined : v })}
          options={[
            { value: ANY, label: 'Any language' },
            ...[...languages].map(([value, label]) => ({ value, label })),
          ]}
        />
      </div>
      {(find || (b && b.people > 0)) && (
        <FindPerson value={find ?? ''} onChange={(v) => change({ q: v || undefined })} />
      )}
      <div ref={top} />

      {q.isError ? (
        <LoadError what="the leaderboard" error={q.error} onRetry={q.refetch} />
      ) : !b ? (
        <RowsSkeleton rows={8} label="Loading the leaderboard" />
      ) : (
        <>
          {b.pending && (
            <p className="muted small text-center" role="status">
              Still adding up some people’s time…
            </p>
          )}
          {b.data.length === 0 ? (
            <p className="empty-note">
              {find
                ? `Nobody on this leaderboard matches “${find}”.`
                : country || language
                  ? 'Nobody here matches that yet.'
                  : 'Nobody has coded and joined yet. You could be first.'}
            </p>
          ) : (
            <Ranking rows={b.data} label="Leaderboard" org={org} />
          )}
          <Pagination
            page={b.page}
            totalPages={b.pages}
            onChange={(page) => {
              onView({ ...view, page: page > 1 ? page : undefined })
              top.current?.scrollIntoView({ block: 'start' })
            }}
          />
          {b.you && (
            <ol className="standings ranking your-place" aria-label="Your place">
              <RankedRow row={b.you} org={org} />
            </ol>
          )}
          {b.people > 0 && (
            <p className="muted small text-center">
              {find && b.matches > 0 && `${b.matches.toLocaleString()} of `}
              {plural(b.people, 'person', 'people')}. Time typed in by hand doesn’t count. Updated every 10 minutes.
            </p>
          )}
          {!find && !country && b.countries.length > 0 && <Countries rows={b.countries} view={place} org={org} />}
          {!find && !language && b.languages.length > 0 && (
            <section className="section">
              <SectionHead title="Languages" aside={<span className="muted small">most used first</span>} />
              <ul className="language-list">
                {b.languages.map((l) => (
                  <li key={l}>
                    <BoardLink {...place} org={org} language={boardSlug(l)}>
                      {l}
                    </BoardLink>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </>
      )}
    </>
  )
}
