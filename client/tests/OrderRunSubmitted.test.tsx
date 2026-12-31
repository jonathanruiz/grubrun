import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter, Routes, Route } from 'react-router'
import OrderRunSubmitted from '../src/components/OrderRunSubmitted'
import { formatCloseTime } from '../src/models/time'

// OrderRunSubmitted reads its data from the router location state (set by
// OrderRunForm on navigation), so we seed MemoryRouter with that state.
const runState = {
  orderId: 'ABC12',
  name: 'Alice',
  email: 'alice@example.com',
  location: 'Taco Place',
  max: 5,
  expiresAt: '2026-12-30T23:30:00Z' as string | undefined,
}

function renderWithState(state: typeof runState) {
  return render(
    <MemoryRouter
      initialEntries={[{ pathname: `/orderSubmitted/${state.orderId}`, state }]}
    >
      <Routes>
        <Route path="/orderSubmitted/:orderId" element={<OrderRunSubmitted />} />
      </Routes>
    </MemoryRouter>
  )
}

describe('OrderRunSubmitted', () => {
  it('renders the submitted order details', () => {
    renderWithState(runState)

    expect(screen.getByText('Order Submitted')).toBeInTheDocument()
    expect(screen.getByText('Alice')).toBeInTheDocument()
    expect(screen.getByText('alice@example.com')).toBeInTheDocument()
    expect(screen.getByText('Taco Place')).toBeInTheDocument()
    expect(screen.getByText('5')).toBeInTheDocument()
  })

  it("shows when the run closes in the viewer's timezone", () => {
    renderWithState(runState)

    expect(screen.getByText('Closes at:')).toBeInTheDocument()
    const time = screen.getByText(formatCloseTime(new Date('2026-12-30T23:30:00Z')))
    expect(time).toHaveAttribute('dateTime', '2026-12-30T23:30:00Z')
  })

  it('leaves out the close time when there is none', () => {
    renderWithState({ ...runState, expiresAt: undefined })

    expect(screen.queryByText('Closes at:')).not.toBeInTheDocument()
  })

  it('links to the order run page for the given orderId', () => {
    renderWithState(runState)

    // The link is built from the page's own origin, whatever host serves it.
    const url = `${window.location.origin}/order/ABC12`
    const link = screen.getByRole('link', { name: url })
    expect(link).toHaveAttribute('href', url)
  })
})
