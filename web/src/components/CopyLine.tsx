import { useState } from 'react'

/** A line to copy: a command, or a key to paste when a command asks. Keys
 * stay out of commands, so they never land in shell history. */
export function CopyLine({ label, text }: { label: string; text: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <div style={{ display: 'grid', gap: '0.35rem' }}>
      <span className="label">{label}</span>
      <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'stretch' }}>
        <pre className="plain-input" style={{ margin: 0, flex: 1, whiteSpace: 'pre-wrap', wordBreak: 'break-all' }}>
          {text}
        </pre>
        <button
          type="button"
          className="btn btn-sm"
          onClick={async () => {
            await navigator.clipboard.writeText(text)
            setCopied(true)
          }}
        >
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
    </div>
  )
}
