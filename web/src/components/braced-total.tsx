import type { CSSProperties } from 'react'
import { duration, hoursMinutes } from '../lib/format'

/** One of the logo's braces, as tall as the figure beside it. */
export function Brace({ side }: { side: 'left' | 'right' }) {
  return (
    <svg
      className="brace"
      viewBox={side === 'left' ? '4 8 44 104' : '72 8 44 104'}
      preserveAspectRatio="none"
      aria-hidden
      focusable="false"
    >
      <path
        d={
          side === 'left'
            ? 'M44,14 C20,14 24,48 10,60 C24,72 20,106 44,106'
            : 'M76,14 C100,14 96,48 110,60 C96,72 100,106 76,106'
        }
      />
    </svg>
  )
}

/** A page's main figure, held in the logo's braces. It shrinks to fit when
 * the hours run to many digits. */
export function BracedTotal({ seconds, of = 'in total' }: { seconds: number; of?: string }) {
  const { h, m } = hoursMinutes(seconds)
  const hours = h.toLocaleString()
  const digits = hours.length + 2
  return (
    <p
      className="total num"
      role="img"
      aria-label={`${duration(seconds)} ${of}`}
      style={{ '--digits': digits } as CSSProperties}
    >
      <Brace side="left" />
      <span className="total-figure" aria-hidden>
        {hours}
        <small>h</small>
        {String(m).padStart(2, '0')}
        <small>m</small>
      </span>
      <Brace side="right" />
    </p>
  )
}
