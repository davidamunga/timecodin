import assert from 'node:assert/strict'
import { test } from 'node:test'
import { sampleWeek } from './sample-week.ts'

test('the front page’s figures add up', () => {
  const w = sampleWeek()
  assert.equal(w.seconds, w.agents.you_seconds)
  assert.equal(w.spend.total.toFixed(2), '54.28')
  assert.ok(w.agents.alongside_seconds < w.agents.agent_seconds)
})

test('it is the last whole week, Sunday to Saturday', () => {
  for (const [today, first, last] of [
    ['2026-12-23T12:00', '2026-12-13', '2026-12-19'],
    ['2026-12-20T00:30', '2026-12-13', '2026-12-19'],
    ['2026-12-19T23:30', '2026-12-06', '2026-12-12'],
  ]) {
    const { days } = sampleWeek(new Date(today))
    assert.deepEqual([days[0].date, days[6].date, days.length], [first, last, 7])
  }
})
