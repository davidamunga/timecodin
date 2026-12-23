// Checks a pull request's title and description, given as JSON:
//
//   gh pr view --json title,body | node scripts/check-pr.mjs
//
// The title becomes the commit on main, so it follows the commit rules.
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'

const sections = ['What changes', 'Why', 'How it was tested']
const { title, body } = JSON.parse(readFileSync(0, 'utf8'))
const problems = []

const commitlint = join(dirname(createRequire(import.meta.url).resolve('@commitlint/cli/package.json')), 'cli.js')
const lint = spawnSync(process.execPath, [commitlint], { input: title, encoding: 'utf8' })
if (lint.status !== 0) problems.push(`The title breaks the commit rules:\n${lint.stdout}${lint.stderr}`)

// What the template says in comments doesn't count as an answer.
const text = (body ?? '').replace(/\r/g, '').replace(/<!--[\s\S]*?-->/g, '')
const parts = new Map(
  text
    .split(/^## /m)
    .slice(1)
    .map((part) => {
      const [heading, ...rest] = part.split('\n')
      return [heading.trim().toLowerCase(), rest.join('\n').trim()]
    }),
)
for (const section of sections) {
  if (!parts.get(section.toLowerCase())) problems.push(`The description needs something under "## ${section}".`)
}

if (problems.length > 0) {
  console.error(`${problems.join('\n')}\n\nSee "Pull requests" in CONTRIBUTING.md.`)
  process.exit(1)
}
console.log('The title and description are fine.')
