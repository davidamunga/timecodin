import { useHotkey } from '@tanstack/react-hotkeys'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import { LinkButton } from '@/components/base/buttons/link-button'
import { ReportSkeleton } from '../components/loading'
import { LoadError } from '../components/ui/feedback'
import { CustomPeriod, PeriodControls } from '../components/ui/period-controls'
import { Compare } from '../features/overview/compare'
import { FirstRun } from '../features/overview/first-run'
import { Report } from '../features/overview/report'
import { ShareWeek } from '../features/overview/share-week'
import { Today } from '../features/overview/today'
import { useOrg } from '../hooks/use-org'
import { periodSearch, usePeriod } from '../hooks/use-period'
import { api } from '../lib/api'
import { label } from '../lib/format'
import { type CompareMode, comparison } from '../lib/period'
import { summariesQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/')({ validateSearch: periodSearch, component: Overview })

function Overview() {
  const org = useOrg()
  const p = usePeriod('7')
  const [mode, setMode] = useState<CompareMode>('previous')
  const [comparing, setComparing] = useState(false)
  useHotkey('C', () => setComparing((c) => !c))

  const q = useQuery({ ...summariesQuery(org.slug, p.period), placeholderData: keepPreviousData })
  const before = useQuery({
    ...summariesQuery(org.slug, comparison(p.period, mode)),
    placeholderData: keepPreviousData,
  })
  // While the period changes, never one period beside the comparison of another.
  const prev = before.isPlaceholderData === q.isPlaceholderData ? before.data : undefined
  const s = q.data

  return (
    <div className="page overview">
      <Today org={org} />
      <div className="ov-controls">
        <p className="eyebrow">
          <span className="ov-period">{label.range(s?.start ?? p.period.start, s?.end ?? p.period.end)}</span>
          {' · '}
          <LinkButton
            variant="secondary"
            size="small"
            aria-pressed={comparing}
            aria-keyshortcuts="C"
            onClick={() => setComparing(!comparing)}
          >
            {comparing ? 'Hide comparison' : 'Compare'}
          </LinkButton>
          {s && s.cumulative_total.seconds > 0 && (
            <>
              {' · '}
              <LinkButton
                variant="secondary"
                size="small"
                href={api.reportUrl(org.slug, p.period.start, p.period.end)}
                download
              >
                CSV
              </LinkButton>
              {' · '}
              <ShareWeek shown={p.period} />
            </>
          )}
        </p>
        <PeriodControls period={p} custom />
        <CustomPeriod period={p} />
      </div>

      {q.isError ? (
        <LoadError what="this period" error={q.error} onRetry={q.refetch} />
      ) : !s ? (
        <ReportSkeleton />
      ) : s.cumulative_total.seconds === 0 && p.isCurrent ? (
        <FirstRun org={org} />
      ) : (
        <>
          {comparing && <Compare s={s} prev={prev} mode={mode} onMode={setMode} />}
          <Report
            s={s}
            prev={prev}
            prevLoading={!prev && !before.isError}
            prevLabel={mode === 'year' ? 'the same dates last year' : 'the period before'}
            org={org}
          />
        </>
      )}
    </div>
  )
}
