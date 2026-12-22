/** A thin bar filling toward a target. */
export function ProgressBar({
  label,
  value,
  max,
  reached,
  color,
}: {
  label: string
  value: number
  max: number
  reached?: boolean
  color?: string
}) {
  const pct = Math.min(100, (value / max) * 100)
  return (
    <div
      className={reached ? 'ms-bar reached' : 'ms-bar'}
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(pct)}
      aria-label={label}
    >
      <i style={{ width: `${pct}%`, background: reached ? undefined : color }} />
    </div>
  )
}
