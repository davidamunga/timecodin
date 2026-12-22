import { useQuery } from '@tanstack/react-query'
import { RowsSkeleton } from '../../components/loading'
import { LoadError } from '../../components/ui/feedback'
import { SelectField } from '../../components/ui/fields'
import { Segmented } from '../../components/ui/segmented'
import type { BoardDays } from '../../lib/api'
import type { BoardSearch } from '../../lib/board-search'
import { countryName } from '../../lib/countries'
import { plural } from '../../lib/format'
import { leaderboardQuery } from '../../lib/queries'
import { Countries } from './countries'
import { RankedRow, Ranking } from './ranking'

const ANY = 'any'
const PERIODS = [
  { value: '7', label: '7 days' },
  { value: '30', label: '30 days' },
] as const

/** Everyone who chose to be ranked, by period, country and language. */
export function Leaderboard({ search, onSearch }: { search: BoardSearch; onSearch: (next: BoardSearch) => void }) {
  const { days = 7, country, language } = search
  const q = useQuery(leaderboardQuery(days, country, language))
  const b = q.data
  // What is picked stays on offer, even when nobody matches it.
  const codes = [...new Set([...(country ? [country] : []), ...(b?.countries.map((c) => c.code) ?? [])])]
  const languages = [...new Set([...(language ? [language] : []), ...(b?.languages ?? [])])]

  return (
    <>
      <div className="page-controls board-controls">
        <Segmented
          label="Period"
          value={String(days) as '7' | '30'}
          onChange={(v) => onSearch({ ...search, days: v === '7' ? undefined : (Number(v) as BoardDays) })}
          options={PERIODS}
        />
        <SelectField
          label="Country"
          value={country ?? ANY}
          onChange={(v) => onSearch({ ...search, country: v === ANY ? undefined : v })}
          options={[
            { value: ANY, label: 'Everywhere' },
            ...codes.map((c) => ({ value: c, label: countryName(c) })).sort((a, z) => a.label.localeCompare(z.label)),
          ]}
        />
        <SelectField
          label="Language"
          value={language ?? ANY}
          onChange={(v) => onSearch({ ...search, language: v === ANY ? undefined : v })}
          options={[{ value: ANY, label: 'Any language' }, ...languages.map((l) => ({ value: l, label: l }))]}
        />
      </div>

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
              {country || language
                ? 'Nobody here matches that yet.'
                : 'Nobody has coded and joined yet. You could be first.'}
            </p>
          ) : (
            <Ranking rows={b.data} label="Leaderboard" />
          )}
          {b.you && (
            <ol className="standings ranking your-place" aria-label="Your place">
              <RankedRow row={b.you} />
            </ol>
          )}
          <p className="muted small text-center">
            {plural(b.people, 'person', 'people')}. Time typed in by hand doesn’t count. Updated every 10 minutes.
          </p>
          {!country && b.countries.length > 0 && (
            <Countries rows={b.countries} onPick={(code) => onSearch({ ...search, country: code })} />
          )}
        </>
      )}
    </>
  )
}
