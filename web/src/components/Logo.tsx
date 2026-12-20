/** The TimeCodin mark: a pair of code braces holding clock hands.
 * `small` drops the hands for sizes under ~24px, where they would blur. */
export function LogoMark({ size = 22, small = false, className }: { size?: number; small?: boolean; className?: string }) {
  return (
    <svg className={className} width={size} height={size} viewBox="0 0 120 120" aria-hidden focusable="false">
      <g fill="none" stroke="currentColor" strokeWidth={small ? 14 : 10} strokeLinecap="round">
        <path d="M44,14 C20,14 24,48 10,60 C24,72 20,106 44,106" />
        <path d="M76,14 C100,14 96,48 110,60 C96,72 100,106 76,106" />
      </g>
      {small ? (
        <circle cx="60" cy="60" r="9" fill="var(--logo-hand)" />
      ) : (
        <g stroke="var(--logo-hand)" strokeWidth="9" strokeLinecap="round">
          <line x1="60" y1="60" x2="60" y2="32" />
          <line x1="60" y1="60" x2="79" y2="72" />
        </g>
      )}
    </svg>
  )
}

/** Mark and name together, for headers and sign-in pages. */
export function Wordmark() {
  return (
    <>
      <LogoMark className="wordmark-mark" />
      <span className="wordmark-name">
        timecodin
      </span>
    </>
  )
}
