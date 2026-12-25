import assert from 'node:assert/strict'
import test from 'node:test'
import { isStationVisibleInYear } from '../src/components/stationHistory.ts'

test('stations without an opening year appear starting in the current year', () => {
  const station = {}

  assert.equal(isStationVisibleInYear(station, 2025, 2026), false)
  assert.equal(isStationVisibleInYear(station, 2026, 2026), true)
})

test('a known opening year takes precedence over the current year', () => {
  const station = { year: 2020 }

  assert.equal(isStationVisibleInYear(station, 2019, 2026), false)
  assert.equal(isStationVisibleInYear(station, 2020, 2026), true)
})
