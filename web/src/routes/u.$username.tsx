import { useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { Ledger } from '../components/Ledger'
import { SectionHead } from '../components/Masthead'
import { api, type PublicProfile } from '../lib/api'
import { duration, hoursMinutes, label } from '../lib/format'
import { RowsSkeleton } from '../components/Loading'
import { Wordmark } from '../components/Logo'

/** A page anyone can open, for people who choose to share their coding time. */
export const Route = createFileRoute('/u/$username')({ component: Profile })

const RANGES = ['7', '30', '365'] as const
const RANGE_LABEL = { '7': 'Week', '30': '30 days', '365': 'Year' } as const

function Profile() {
  const { username } = Route.useParams()
  const [range, setRange] = useState<(typeof RANGES)[number]>('30')
  const q = useQuery({
    queryKey: ['public', username, range],
    queryFn: () => api.publicProfile(username, Number(range)),
    placeholderData: keepPreviousData,
    retry: false,
  })

  return (
    <main className="stage public">
      <div className="page">
        <header className="public-head">
          <Link to="/" className="wordmark" aria-label="TimeCodin">
            <Wordmark />
          </Link>
          <h1>{username}</h1>
          {q.data && <p className="muted small">{label.range(q.data.start, q.data.end)}</p>}
        </header>

        {q.isError ? (
          <p className="empty-note">There is no public profile called {username}.</p>
        ) : !q.data ? (
          <RowsSkeleton rows={6} label="Loading profile" />
        ) : (
          <>
            <div className="hero" style={{ marginBottom: '1.5rem' }}>
              <SegmentedControl aria-label="Period" className="segmented" value={range} onValueChange={(v) => v && setRange(v as typeof range)}>
                <SegmentedControlIndicator />
                {RANGES.map((r) => (
                  <SegmentedControlItem key={r} value={r}>
                    {RANGE_LABEL[r]}
                  </SegmentedControlItem>
                ))}
              </SegmentedControl>
            </div>
            <Body p={q.data} />
          </>
        )}
        <p className="public-foot muted small">
          Tracked with TimeCodin, a self-hostable time tracker for WakaTime editor plugins.
        </p>
      </div>
    </main>
  )
}

function Body({ p }: { p: PublicProfile }) {
  const { h, m } = hoursMinutes(p.total_seconds)
  const max = Math.max(1, ...p.daily.map((d) => d.total_seconds))
  const avg = p.total_seconds / p.daily.length
  return (
    <>
      <section className="hero" aria-label="Summary">
        <p className="score num" aria-label={`${duration(p.total_seconds)} in total`}>
          {h}
          <small>h</small>
          {String(m).padStart(2, '0')}
          <small>m</small>
        </p>
        <p className="lede">
          Coded on <b>{p.active_days}</b> of {p.daily.length} days, {duration(avg)} a day on average
          {p.languages[0] && p.languages[0].name !== 'Other' && (
            <>
              , mostly in <b>{p.languages[0].name}</b>
            </>
          )}
          .
        </p>
      </section>

      <div className="spark" role="img" aria-label={`Time per day over ${p.daily.length} days`}>
        {p.daily.map((d) => (
          <i key={d.date} style={{ height: `${Math.max(d.total_seconds > 0 ? 6 : 2, (d.total_seconds / max) * 100)}%` }} title={`${label.long(d.date)}: ${duration(d.total_seconds)}`} data-on={d.total_seconds > 0 || undefined} />
        ))}
      </div>

      <section className="section split two">
        <div>
          <SectionHead title="Languages" />
          <Ledger items={p.languages} noun="language" />
        </div>
        <div>
          <SectionHead title="Editors" />
          <Ledger items={p.editors} noun="editor" />
        </div>
      </section>

      {p.projects && (
        <section className="section">
          <SectionHead title="Projects" />
          <Ledger items={p.projects} noun="project" />
        </section>
      )}
    </>
  )
}
