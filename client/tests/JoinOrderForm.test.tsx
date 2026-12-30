import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import JoinOrderForm from '../src/components/JoinOrderForm'

// Capture navigation calls without a real router.
const mockNavigate = vi.fn()
vi.mock('react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('react-router')>()
  return { ...actual, useNavigate: () => mockNavigate }
})

function renderForm() {
  return render(
    <MemoryRouter>
      <JoinOrderForm />
    </MemoryRouter>
  )
}

async function join(user: ReturnType<typeof userEvent.setup>, value: string) {
  await user.type(screen.getByLabelText(/order code/i), value)
  await user.click(screen.getByRole('button', { name: /join/i }))
}

beforeEach(() => {
  mockNavigate.mockReset()
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('JoinOrderForm', () => {
  it('shows an error and does not look up an invalid code', async () => {
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    const user = userEvent.setup()
    renderForm()

    await join(user, 'AB1')

    expect(await screen.findByText(/5-character order code/i)).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(mockNavigate).not.toHaveBeenCalled()
  })

  it('requires a code', async () => {
    vi.stubGlobal('fetch', vi.fn())
    const user = userEvent.setup()
    renderForm()

    await user.click(screen.getByRole('button', { name: /join/i }))

    expect(await screen.findByText('Order code is required')).toBeInTheDocument()
  })

  it('looks up the run and navigates to its page when it exists', async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 200 })
    vi.stubGlobal('fetch', fetchMock)
    const user = userEvent.setup()
    renderForm()

    await join(user, 'abc12')

    await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith('/order/ABC12'))
    expect(fetchMock).toHaveBeenCalledWith('/api/getOrderRun?orderId=ABC12')
  })

  it('accepts the share link', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, status: 200 }))
    const user = userEvent.setup()
    renderForm()

    await join(user, 'https://grubrun.example/order/XYZ99')

    await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith('/order/XYZ99'))
  })

  it('says so and stays on the page when the run does not exist', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, status: 404 }))
    const user = userEvent.setup()
    renderForm()

    await join(user, 'NOPE1')

    expect(await screen.findByRole('alert')).toHaveTextContent('Order run NOPE1 not found')
    expect(mockNavigate).not.toHaveBeenCalled()
  })

  it('shows an error and stays on the page when the server is unreachable', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    const user = userEvent.setup()
    renderForm()

    await join(user, 'ABC12')

    expect(await screen.findByRole('alert')).toHaveTextContent("Couldn't reach the server")
    expect(mockNavigate).not.toHaveBeenCalled()
  })
})
