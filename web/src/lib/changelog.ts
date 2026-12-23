import { REPO } from './project.ts'

type Release = { version: string; intro: string[]; changes: string[] }

/** Reads CHANGELOG.md: a "## 0.7.0" for each version, then paragraphs and one
 * list. The headings changesets adds ("### Minor Changes") say nothing to
 * people, so they are left out. */
export function parseChangelog(text: string): Release[] {
  return text
    .split(/^## /m)
    .slice(1)
    .map((part) => {
      const [version, ...lines] = part.split(/\r?\n/)
      const release: Release = { version: version.trim(), intro: [], changes: [] }
      let open: string[] | null = null
      for (const line of lines) {
        const words = line.trim()
        if (!words || words.startsWith('### ')) {
          open = null
        } else if (/^[-*] /.test(line)) {
          open = release.changes
          open.push(words.slice(2))
        } else if (open) {
          open[open.length - 1] += ` ${words}`
        } else {
          // A second paragraph of a change is indented under it.
          const last = release.changes.length - 1
          if (/^\s/.test(line) && last >= 0) release.changes[last] += ` ${words}`
          else {
            open = release.intro
            open.push(words)
          }
        }
      }
      return release
    })
}

export type Inline = { text: string } | { code: string } | { bold: Inline[] } | { href: string; label: string }

/** The little Markdown a change is written in: bold, code and links. */
export function parseInline(text: string): Inline[] {
  const out: Inline[] = []
  let at = 0
  for (const m of text.matchAll(/\*\*(.+?)\*\*|`([^`]+)`|\[([^\]]+)\]\(([^)\s]+)\)/g)) {
    if (m.index > at) out.push({ text: text.slice(at, m.index) })
    if (m[1]) out.push({ bold: parseInline(m[1]) })
    else if (m[2]) out.push({ code: m[2] })
    else out.push({ label: m[3], href: /^https?:/.test(m[4]) ? m[4] : `${REPO}/blob/main/${m[4]}` })
    at = m.index + m[0].length
  }
  if (at < text.length) out.push({ text: text.slice(at) })
  return out
}
