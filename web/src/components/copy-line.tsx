import { CopyButton } from './ui/copy-button'

/** A line to copy: a command, or a key to paste when a command asks. Keys
 * stay out of commands, so they never land in shell history. */
export function CopyLine({ label, text }: { label: string; text: string }) {
  return (
    <div className="copy-line">
      <span className="label">{label}</span>
      <div className="copy-box">
        <pre>{text}</pre>
        <CopyButton text={text} />
      </div>
    </div>
  )
}
