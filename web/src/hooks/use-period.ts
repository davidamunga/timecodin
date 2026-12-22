import { useHotkey } from '@tanstack/react-hotkeys'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { cleanPeriod, dayString, type Period, rangeEndingToday } from '../lib/period'

export const RANGES = ['7', '30', '90'] as const
export type Range = (typeof RANGES)[number] | 'custom'

/** The period a page shows, as it appears in the address: ?range=30&back=1,
 * or ?from=…&to=… for one picked by hand. */
export type PeriodSearch = { range?: 7 | 30 | 90; back?: number; from?: string; to?: string }

export function periodSearch(s: Record<string, unknown>): PeriodSearch {
  const custom = cleanPeriod(s.from, s.to, dayString(new Date()))
  if (custom) return { from: custom.start, to: custom.end }
  const range = ([7, 30, 90] as const).find((r) => r === Number(s.range))
  const back = Number(s.back)
  return { range, back: Number.isInteger(back) && back > 0 && back <= 1000 ? back : undefined }
}

/** Reads and changes the period in the address, so a reload, the back button
 * and a shared link all show the same days. Binds 1, 2, 3 and [ ]. */
export function usePeriod(initial: '7' | '30' | '90') {
  const search = useSearch({ strict: false }) as PeriodSearch
  const navigate = useNavigate()
  const today = dayString(new Date())
  const custom = cleanPeriod(search.from, search.to, today)
  const range: Range = custom ? 'custom' : ((search.range ? String(search.range) : initial) as Range)
  const back = custom ? 0 : (search.back ?? 0)
  const days = Number(custom ? 0 : range)
  const period: Period = custom ?? rangeEndingToday(days, back * days)

  const go = (next: PeriodSearch) =>
    navigate({
      to: '.',
      search: (prev: Record<string, unknown>) =>
        ({ ...prev, range: undefined, back: undefined, from: undefined, to: undefined, ...next }) as never,
      replace: true,
      resetScroll: false,
    })
  const pick = (r: Range) => {
    if (r === 'custom') return setCustom(rangeEndingToday(14))
    go({ range: r === initial ? undefined : (Number(r) as 7 | 30 | 90) })
  }
  const setCustom = (p: Period) => {
    const ok = cleanPeriod(p.start, p.end, today)
    if (ok) go({ from: ok.start, to: ok.end })
  }
  const move = (by: number) => go({ range: search.range, back: Math.max(0, back + by) || undefined })
  const earlier = () => move(1)
  const later = () => move(-1)

  useHotkey('1', () => pick('7'))
  useHotkey('2', () => pick('30'))
  useHotkey('3', () => pick('90'))
  useHotkey('[', earlier, { enabled: !custom })
  useHotkey(']', later, { enabled: !custom })

  return { period, range, today, pick, setCustom, earlier, later, isCurrent: back === 0, isCustom: !!custom }
}

export type PeriodState = ReturnType<typeof usePeriod>
