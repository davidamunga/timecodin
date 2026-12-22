import assert from 'node:assert/strict'
import { test } from 'node:test'
import { addDays, cleanPeriod, comparison, daysBetween, rangeEndingToday } from './period.ts'

const today = new Date(2026, 11, 22)

test('a range ends today and counts both ends', () => {
  assert.deepEqual(rangeEndingToday(7, 0, today), { start: '2026-12-16', end: '2026-12-22' })
  assert.deepEqual(rangeEndingToday(1, 0, today), { start: '2026-12-22', end: '2026-12-22' })
  assert.deepEqual(rangeEndingToday(7, 7, today), { start: '2026-12-09', end: '2026-12-15' })
})

test('days are counted across months, leap years and clock changes', () => {
  assert.equal(daysBetween('2024-02-28', '2024-03-01'), 3)
  assert.equal(daysBetween('2026-01-01', '2026-12-31'), 365)
  assert.equal(addDays('2026-12-31', 1), '2027-01-01')
})

test('the period before touches the current one without overlapping', () => {
  assert.deepEqual(comparison({ start: '2026-12-16', end: '2026-12-22' }, 'previous'), {
    start: '2026-12-09',
    end: '2026-12-15',
  })
  assert.deepEqual(comparison({ start: '2026-12-16', end: '2026-12-22' }, 'year'), {
    start: '2025-12-16',
    end: '2025-12-22',
  })
})

test('a linked period is held to real days, today and a year', () => {
  assert.deepEqual(cleanPeriod('2026-12-01', '2027-05-01', '2026-12-22'), { start: '2026-12-01', end: '2026-12-22' })
  assert.deepEqual(cleanPeriod('2026-12-30', '2027-05-01', '2026-12-22'), { start: '2026-12-22', end: '2026-12-22' })
  assert.equal(cleanPeriod('2026-02-31', '2026-03-05', '2026-12-22'), null)
  assert.equal(cleanPeriod('2020-01-01', '2026-01-01', '2026-12-22'), null)
  assert.equal(cleanPeriod(undefined, '2026-01-01', '2026-12-22'), null)
})
