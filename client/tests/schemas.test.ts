import { describe, it, expect } from 'vitest'
import { LIMITS, TTL_LIMITS, OrderRunFormSchema, OrderFormSchema } from '../src/models/schemas'

describe('OrderRunFormSchema', () => {
  const valid = {
    name: 'Alice',
    email: 'alice@example.com',
    location: 'Taco Place',
    max: 5,
  }

  it('accepts a well-formed order run', () => {
    const result = OrderRunFormSchema.safeParse(valid)
    expect(result.success).toBe(true)
  })

  it('rejects an invalid email', () => {
    const result = OrderRunFormSchema.safeParse({ ...valid, email: 'not-an-email' })
    expect(result.success).toBe(false)
    if (!result.success) {
      expect(result.error.issues.some((i) => i.path[0] === 'email')).toBe(true)
    }
  })

  it('rejects a missing required field', () => {
    const { name: _name, ...withoutName } = valid
    const result = OrderRunFormSchema.safeParse(withoutName)
    expect(result.success).toBe(false)
  })

  it('rejects max when it is not a number', () => {
    const result = OrderRunFormSchema.safeParse({ ...valid, max: '5' })
    expect(result.success).toBe(false)
    if (!result.success) {
      expect(result.error.issues.some((i) => i.path[0] === 'max')).toBe(true)
    }
  })
})

describe('OrderRunFormSchema limits (match the server)', () => {
  const valid = {
    name: 'Alice',
    email: 'alice@example.com',
    location: 'Taco Place',
    max: 5,
  }
  const issueFor = (input: object, field: string) => {
    const result = OrderRunFormSchema.safeParse(input)
    return result.success ? undefined : result.error.issues.find((i) => i.path[0] === field)?.message
  }

  it('trims fields', () => {
    const result = OrderRunFormSchema.safeParse({ ...valid, name: '  Alice ', email: ' alice@example.com ' })
    expect(result.success && result.data).toMatchObject({ name: 'Alice', email: 'alice@example.com' })
  })

  it('accepts values exactly at the limits', () => {
    const result = OrderRunFormSchema.safeParse({
      ...valid,
      name: 'x'.repeat(LIMITS.name),
      location: 'x'.repeat(LIMITS.location),
      max: LIMITS.maxOrders,
    })
    expect(result.success).toBe(true)
  })

  it('rejects blank and over-long text', () => {
    expect(issueFor({ ...valid, name: '   ' }, 'name')).toBe('Name is required')
    expect(issueFor({ ...valid, name: 'x'.repeat(LIMITS.name + 1) }, 'name')).toBe('Name must be at most 50 characters')
    expect(issueFor({ ...valid, location: 'x'.repeat(LIMITS.location + 1) }, 'location')).toBe('Location must be at most 80 characters')
    expect(issueFor({ ...valid, email: 'a'.repeat(LIMITS.email) + '@example.com' }, 'email')).toBe('Email must be at most 100 characters')
  })

  it('rejects max outside 1 to 99 and non-whole numbers', () => {
    expect(issueFor({ ...valid, max: 0 }, 'max')).toBe('Enter a number from 1 to 99')
    expect(issueFor({ ...valid, max: 100 }, 'max')).toBe('Enter a number from 1 to 99')
    expect(issueFor({ ...valid, max: 2.5 }, 'max')).toBe('Enter a whole number')
    expect(issueFor({ ...valid, max: NaN }, 'max')).toBe('Enter a number')
  })
})

describe('OrderRunFormSchema ttlMinutes (match the server)', () => {
  const valid = {
    name: 'Alice',
    email: 'alice@example.com',
    location: 'Taco Place',
    max: 5,
  }
  const ttlIssue = (ttlMinutes: unknown) => {
    const result = OrderRunFormSchema.safeParse({ ...valid, ttlMinutes })
    return result.success ? undefined : result.error.issues.find((i) => i.path[0] === 'ttlMinutes')?.message
  }

  it('may be left out, for the server to default', () => {
    expect(OrderRunFormSchema.safeParse(valid).success).toBe(true)
  })

  it('accepts any whole number of minutes from 1 to 24 hours', () => {
    for (const ttlMinutes of [TTL_LIMITS.min, 137, TTL_LIMITS.max]) {
      expect(ttlIssue(ttlMinutes)).toBeUndefined()
    }
  })

  it('rejects lengths outside the range and non-whole numbers', () => {
    expect(ttlIssue(0)).toBe('Enter minutes from 1 to 1440 (24 hours)')
    expect(ttlIssue(TTL_LIMITS.max + 1)).toBe('Enter minutes from 1 to 1440 (24 hours)')
    expect(ttlIssue(1.5)).toBe('Enter a whole number of minutes')
    expect(ttlIssue(NaN)).toBe('Enter a number of minutes')
  })
})

describe('OrderFormSchema', () => {
  it('accepts a well-formed order', () => {
    const result = OrderFormSchema.safeParse({ name: 'Bob', order: 'Burrito' })
    expect(result.success).toBe(true)
  })

  it('rejects a missing order field', () => {
    const result = OrderFormSchema.safeParse({ name: 'Bob' })
    expect(result.success).toBe(false)
  })

  it('rejects a blank or over-long order', () => {
    expect(OrderFormSchema.safeParse({ name: 'Bob', order: '  ' }).success).toBe(false)
    expect(OrderFormSchema.safeParse({ name: 'Bob', order: 'x'.repeat(LIMITS.order + 1) }).success).toBe(false)
    expect(OrderFormSchema.safeParse({ name: 'Bob', order: 'x'.repeat(LIMITS.order) }).success).toBe(true)
  })
})
