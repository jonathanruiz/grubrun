import { describe, it, expect } from 'vitest'
import { parseOrderId } from '../src/models/orderId'

describe('parseOrderId', () => {
  it('accepts a bare code', () => {
    expect(parseOrderId('ABC12')).toBe('ABC12')
  })

  it('uppercases and trims the code', () => {
    expect(parseOrderId('  abc12 ')).toBe('ABC12')
  })

  it('reads the code from a share link', () => {
    expect(parseOrderId('https://grubrun.example/order/ABC12')).toBe('ABC12')
    expect(parseOrderId('http://localhost:5173/order/abc12/')).toBe('ABC12')
    expect(parseOrderId('/order/ABC12?ref=x')).toBe('ABC12')
  })

  it('rejects input without a valid code', () => {
    expect(parseOrderId('')).toBeUndefined()
    expect(parseOrderId('ABC1')).toBeUndefined()
    expect(parseOrderId('ABC123')).toBeUndefined()
    expect(parseOrderId('AB-12')).toBeUndefined()
    expect(parseOrderId('https://grubrun.example/order/')).toBeUndefined()
    expect(parseOrderId('https://grubrun.example/order/TOOLONG')).toBeUndefined()
  })
})
