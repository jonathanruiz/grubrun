import { describe, it, expect } from 'vitest'
import { formatCloseTime, formatRemaining } from '../src/models/time'

describe('formatCloseTime', () => {
  // 5:00 AM on the 30th in New York, 7:00 PM on the 30th in Tokyo.
  const now = new Date('2026-12-30T10:00:00Z')

  it("shows the time in the viewer's timezone", () => {
    const closes = new Date('2026-12-30T23:30:00Z')
    expect(formatCloseTime(closes, now, 'America/New_York')).toMatch(/^6:30\sPM EST$/)
    expect(formatCloseTime(closes, now, 'UTC')).toMatch(/^11:30\sPM UTC$/)
  })

  it('adds the weekday when the run closes on another day', () => {
    // The 30th in UTC, but the 31st in Tokyo.
    const closes = new Date('2026-12-30T23:30:00Z')
    expect(formatCloseTime(closes, now, 'Asia/Tokyo')).toMatch(/^Thu,? 8:30\sAM GMT\+9$/)
  })
})

describe('formatRemaining', () => {
  it('shows minutes and seconds under an hour', () => {
    expect(formatRemaining(4 * 60_000 + 5_999)).toBe('4:05')
    expect(formatRemaining(42_000)).toBe('0:42')
  })

  it('shows hours from an hour up', () => {
    expect(formatRemaining(3_600_000 + 4 * 60_000 + 5_000)).toBe('1:04:05')
    expect(formatRemaining(24 * 3_600_000)).toBe('24:00:00')
  })

  it('never goes below zero', () => {
    expect(formatRemaining(-5_000)).toBe('0:00')
  })
})
