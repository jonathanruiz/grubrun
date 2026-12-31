import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act, renderHook } from '@testing-library/react'
import { useCountdown } from '../src/hooks/useCountdown'

const START = new Date('2026-12-30T18:00:00Z')

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(START)
})

afterEach(() => {
  vi.useRealTimers()
})

const inMs = (ms: number) => new Date(START.getTime() + ms).toISOString()

describe('useCountdown', () => {
  it('reports the time left and counts down every second', () => {
    const { result } = renderHook(() => useCountdown(inMs(5_000)))
    expect(result.current).toEqual({ remainingMs: 5_000, closed: false })

    act(() => vi.advanceTimersByTime(1_000))
    expect(result.current).toEqual({ remainingMs: 4_000, closed: false })
  })

  it('closes once the time has passed and stops ticking', () => {
    const { result } = renderHook(() => useCountdown(inMs(2_000)))

    act(() => vi.advanceTimersByTime(2_000))
    expect(result.current).toEqual({ remainingMs: 0, closed: true })
    expect(vi.getTimerCount()).toBe(0)
  })

  it('is closed straight away for a time in the past', () => {
    const { result } = renderHook(() => useCountdown(inMs(-60_000)))
    expect(result.current).toEqual({ remainingMs: 0, closed: true })
  })

  it('reports nothing without a valid time', () => {
    for (const expiresAt of [undefined, '', 'not a time']) {
      const { result } = renderHook(() => useCountdown(expiresAt))
      expect(result.current).toEqual({ remainingMs: undefined, closed: false })
    }
    expect(vi.getTimerCount()).toBe(0)
  })

  it('follows a new time and clears its timer on unmount', () => {
    const { result, rerender, unmount } = renderHook(({ at }) => useCountdown(at), {
      initialProps: { at: inMs(5_000) },
    })
    rerender({ at: inMs(65_000) })
    expect(result.current.remainingMs).toBe(65_000)
    expect(vi.getTimerCount()).toBe(1)

    unmount()
    expect(vi.getTimerCount()).toBe(0)
  })
})
