import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { AgentReport, DaySummary } from './api.ts'
import { addDays } from './period.ts'
import { cardWeek, weekCard } from './week-card.ts'

const item = (name: string, total_seconds: number) => ({ name, total_seconds, percent: 0 })
const none = { editors: [], operating_systems: [], categories: [], machines: [] }
const week = (hours: number[], languages = ['Go']): DaySummary[] =>
  hours.map((h, i) => ({
    ...none,
    date: addDays('2026-12-14', i),
    total_seconds: h * 3600,
    projects: h ? [item('secret-client', h * 3600)] : [],
    languages: h ? languages.map((l, n) => item(l, (h * 3600) / (n + 1))) : [],
  }))
const agents = { agent_seconds: 7200, cost: 12.5 } as AgentReport['totals']
const names = (c: ReturnType<typeof weekCard>) => c.facts.map((f) => f.name)

test('the week on screen is used, and any other period becomes the last seven days', () => {
  const today = new Date(2026, 11, 23)
  const last = { start: '2026-12-17', end: '2026-12-23' }
  assert.deepEqual(cardWeek({ start: '2026-12-01', end: '2026-12-07' }, today), {
    start: '2026-12-01',
    end: '2026-12-07',
  })
  assert.deepEqual(cardWeek({ start: '2026-11-24', end: '2026-12-23' }, today), last)
  assert.deepEqual(cardWeek({ start: '2026-12-23', end: '2026-12-23' }, today), last)
})

test('a card adds the week up and marks the busiest day once', () => {
  const c = weekCard(week([1, 4, 0, 4, 2, 0, 1.5]), agents, { agents: true, cost: true })
  assert.equal(`${c.hours}h ${c.minutes}m`, '12h 30m')
  assert.deepEqual(
    c.bars.map((b) => b.value),
    ['', '4h 0m', '', '', '', '', ''],
  )
  assert.equal(c.bars[1].share, 1)
  assert.equal(c.bars[2].share, 0)
  assert.deepEqual(names(c), ['Languages', 'Coded on', 'AI agents', 'AI at list prices'])
  assert.equal(c.facts[1].value, '5 days')
})

test('a card never names a project, and leaves out what is switched off', () => {
  const c = weekCard(week([1, 1, 1, 1, 1, 1, 1], ['Go', 'Other', 'TypeScript', 'CSS', 'SQL']), agents, {
    agents: false,
    cost: false,
  })
  assert.ok(!JSON.stringify(c).includes('secret-client'))
  assert.deepEqual(names(c), ['Languages', 'Coded on'])
  assert.equal(c.facts[0].value, 'Go, TypeScript, CSS')
})

test('an empty week has no bars and no languages', () => {
  const c = weekCard(week([0, 0, 0, 0, 0, 0, 0]), undefined, { agents: true, cost: true })
  assert.ok(c.bars.every((b) => b.share === 0 && b.value === ''))
  assert.deepEqual(names(c), ['Coded on'])
})
