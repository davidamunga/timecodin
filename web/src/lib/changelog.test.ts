import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { parseChangelog, parseInline } from './changelog.ts'

test('versions, paragraphs and changes', () => {
  const [a, b] = parseChangelog(
    '# Changelog\n\nIntro.\n\n## 0.2.0\n\n### Minor Changes\n\n- **One.** goes\n  on\n\n  and on\n- Two\n\n## 0.1.0\n\nThe first\nrelease.\n\n- Three\n',
  )
  assert.deepEqual(a, { version: '0.2.0', intro: [], changes: ['**One.** goes on and on', 'Two'] })
  assert.deepEqual(b, { version: '0.1.0', intro: ['The first release.'], changes: ['Three'] })
})

test('bold, code and links', () => {
  assert.deepEqual(parseInline('**A [guide](docs/a.md)** for `x`'), [
    {
      bold: [{ text: 'A ' }, { label: 'guide', href: 'https://github.com/davidamunga/timecodin/blob/main/docs/a.md' }],
    },
    { text: ' for ' },
    { code: 'x' },
  ])
})

test('the real changelog leaves nothing out', () => {
  const releases = parseChangelog(readFileSync(new URL('../../../CHANGELOG.md', import.meta.url), 'utf8'))
  assert.ok(releases.length >= 6)
  for (const r of releases) {
    assert.match(r.version, /^\d+\.\d+\.\d+$/)
    assert.ok(r.changes.length > 0, r.version)
  }
})
