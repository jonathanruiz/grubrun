import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, act } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Routes, Route } from 'react-router'
import OrderCollect from '../src/components/OrderCollect'
import type { OrderRunProps } from '../src/models/schemas'
import { formatCloseTime } from '../src/models/time'

// Minimal fake WebSocket that records instances so a test can drive the
// onopen/onmessage callbacks the component assigns, and assert on send().
class MockWebSocket {
  static instances: MockWebSocket[] = []
  url: string
  onopen: (() => void) | null = null
  onmessage: ((ev: { data: string }) => void) | null = null
  onclose: (() => void) | null = null
  onerror: ((err: unknown) => void) | null = null
  send = vi.fn()
  close = vi.fn()

  constructor(url: string) {
    this.url = url
    MockWebSocket.instances.push(this)
  }

  static latest() {
    return MockWebSocket.instances[MockWebSocket.instances.length - 1]
  }
}

const ORDER_ID = 'ABC12'

// The server returns the run keyed by orderId (data[orderId]), which is the
// shape OrderCollect indexes into.
function runResponse(run: OrderRunProps) {
  return { [ORDER_ID]: run }
}

function makeRun(overrides: Partial<OrderRunProps> = {}): OrderRunProps {
  return {
    orderId: ORDER_ID,
    name: 'Alice',
    email: 'alice@example.com',
    location: 'Taco Place',
    max: 5,
    orders: [{ name: 'Bob', order: 'Burrito' }],
    createdAt: new Date(Date.now() - 60_000).toISOString(),
    expiresAt: new Date(Date.now() + 60 * 60_000).toISOString(),
    ...overrides,
  }
}

// Stub fetch so the on-open GET resolves to the given run.
function stubFetch(run: OrderRunProps) {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: true,
    status: 200,
    json: () => Promise.resolve(runResponse(run)),
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

// Stub fetch so the on-open GET answers with an error status and no run.
function stubFetchStatus(status: number) {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: false,
    status,
    json: () => Promise.reject(new Error('not JSON')),
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

function renderCollect() {
  return render(
    <MemoryRouter initialEntries={[`/order/${ORDER_ID}`]}>
      <Routes>
        <Route path="/order/:orderId" element={<OrderCollect />} />
      </Routes>
    </MemoryRouter>
  )
}

// Fire the component's onopen handler and let the fetch promise chain settle.
// The run is fetched on mount, so this mostly just flushes pending updates.
async function openSocket() {
  await act(async () => {
    MockWebSocket.latest().onopen?.()
  })
}

beforeEach(() => {
  MockWebSocket.instances = []
  vi.stubGlobal('WebSocket', MockWebSocket)
  // OrderCollect calls alert() on the max-reached submit path; jsdom doesn't
  // implement it, so provide a no-op.
  vi.stubGlobal('alert', vi.fn())
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('OrderCollect', () => {
  it('opens a WebSocket and fetches the run, rendering its details', async () => {
    stubFetch(makeRun())
    renderCollect()

    // A socket was created pointing at the ws endpoint.
    expect(MockWebSocket.latest().url).toBe(`ws://${window.location.host}/ws`)

    await openSocket()

    // Location heading and the existing order row render.
    expect(await screen.findByText('Taco Place')).toBeInTheDocument()
    expect(screen.getByText('Bob')).toBeInTheDocument()
    expect(screen.getByText('Burrito')).toBeInTheDocument()
  })

  it('renders orders pushed over the WebSocket after the initial fetch', async () => {
    stubFetch(makeRun({ orders: [] }))
    renderCollect()
    await openSocket()

    // A subsequent WebSocket message adds an order.
    await act(async () => {
      MockWebSocket.latest().onmessage?.({
        data: JSON.stringify(runResponse(makeRun({ orders: [{ name: 'Carol', order: 'Tacos' }] }))),
      })
    })

    expect(await screen.findByText('Carol')).toBeInTheDocument()
    expect(screen.getByText('Tacos')).toBeInTheDocument()
  })

  it('shows the max-reached message and hides the form when the run is full', async () => {
    stubFetch(
      makeRun({ max: 2, orders: [{ name: 'Bob', order: 'Burrito' }, { name: 'Carol', order: 'Tacos' }] })
    )
    renderCollect()
    await openSocket()

    expect(
      await screen.findByText('Maximum number of orders reached for this run.')
    ).toBeInTheDocument()
    // The order form is not rendered in the max-reached state.
    expect(screen.queryByPlaceholderText('Enter your order here')).not.toBeInTheDocument()
  })

  it('shows the order code once the run has loaded', async () => {
    stubFetch(makeRun())
    renderCollect()
    await openSocket()

    expect(await screen.findByText(ORDER_ID)).toBeInTheDocument()
  })

  it('hides the order code when the run is full', async () => {
    stubFetch(
      makeRun({ max: 1, orders: [{ name: 'Bob', order: 'Burrito' }] })
    )
    renderCollect()
    await openSocket()

    expect(
      await screen.findByText('Maximum number of orders reached for this run.')
    ).toBeInTheDocument()
    expect(screen.queryByText(ORDER_ID)).not.toBeInTheDocument()
  })

  it('fetches the run on mount without waiting for the socket to open', async () => {
    const fetchMock = stubFetch(makeRun())
    renderCollect()

    // onopen never fires, yet the run is fetched and the location renders.
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(await screen.findByText('Taco Place')).toBeInTheDocument()
  })

  it('keeps socket data that arrived before the fetch resolved', async () => {
    // Hold the fetch open so a socket snapshot can land first.
    let resolveFetch!: (value: unknown) => void
    vi.stubGlobal(
      'fetch',
      vi.fn().mockReturnValue(new Promise((resolve) => { resolveFetch = resolve }))
    )
    renderCollect()

    const fresher = makeRun({
      orders: [{ name: 'Bob', order: 'Burrito' }, { name: 'Carol', order: 'Tacos' }],
    })
    await act(async () => {
      MockWebSocket.latest().onmessage?.({ data: JSON.stringify(runResponse(fresher)) })
    })

    // The fetch answers with an older copy holding only Bob's order.
    await act(async () => {
      resolveFetch({
        ok: true,
        status: 200,
        json: () => Promise.resolve(runResponse(makeRun())),
      })
    })

    expect(await screen.findByText('Carol')).toBeInTheDocument()
    expect(screen.getByText('Bob')).toBeInTheDocument()
  })

  it('still shows the run when the socket errors', async () => {
    stubFetch(makeRun())
    renderCollect()

    await act(async () => {
      MockWebSocket.latest().onerror?.(new Event('error'))
    })

    expect(await screen.findByText('Taco Place')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('renders nothing until the run has loaded', () => {
    stubFetch(makeRun())
    const { container } = renderCollect()

    // The socket hasn't opened, so the run hasn't been fetched yet.
    expect(container).toBeEmptyDOMElement()
  })

  it('shows not found and no form when the run does not exist', async () => {
    stubFetchStatus(404)
    renderCollect()
    await openSocket()

    expect(
      await screen.findByRole('heading', { name: /order run not found/i })
    ).toBeInTheDocument()
    expect(screen.getByText(new RegExp(ORDER_ID))).toBeInTheDocument()
    expect(screen.queryByPlaceholderText('Enter your order here')).not.toBeInTheDocument()
    expect(MockWebSocket.latest().close).toHaveBeenCalled()
  })

  it('shows an error and no form when the run cannot be loaded', async () => {
    stubFetchStatus(500)
    renderCollect()
    await openSocket()

    expect(await screen.findByRole('alert')).toHaveTextContent(/couldn't load/i)
    expect(screen.queryByPlaceholderText('Enter your order here')).not.toBeInTheDocument()
  })

  it('shows when the run closes and how long is left', async () => {
    const expiresAt = new Date(Date.now() + 90 * 60_000 + 30_000).toISOString()
    stubFetch(makeRun({ expiresAt }))
    renderCollect()
    await openSocket()

    const timer = await screen.findByRole('timer')
    expect(timer).toHaveTextContent(`Closes at ${formatCloseTime(new Date(expiresAt))}`)
    expect(timer).toHaveTextContent(/1:30:\d\d left/)
    expect(screen.getByPlaceholderText('Enter your order here')).toBeInTheDocument()
  })

  it('shows the run as closed and hides the form once it has expired', async () => {
    stubFetch(makeRun({ expiresAt: new Date(Date.now() - 60_000).toISOString() }))
    renderCollect()
    await openSocket()

    expect(await screen.findByText('This run is closed.')).toBeInTheDocument()
    expect(screen.getByText(/stopped taking orders at/)).toBeInTheDocument()
    expect(screen.queryByPlaceholderText('Enter your order here')).not.toBeInTheDocument()
    // The orders collected so far are still shown.
    expect(screen.getByText('Burrito')).toBeInTheDocument()
  })

  it('closes the form when the countdown runs out', async () => {
    stubFetch(makeRun({ expiresAt: new Date(Date.now() + 1_500).toISOString() }))
    renderCollect()
    await openSocket()

    expect(await screen.findByPlaceholderText('Enter your order here')).toBeInTheDocument()
    expect(await screen.findByText('This run is closed.', {}, { timeout: 3_000 })).toBeInTheDocument()
    expect(screen.queryByPlaceholderText('Enter your order here')).not.toBeInTheDocument()
  })

  it('mentions that a missing run may have closed', async () => {
    stubFetchStatus(404)
    renderCollect()
    await openSocket()

    expect(await screen.findByText(/may have closed and been removed/)).toBeInTheDocument()
  })

  it('sends the order over the WebSocket on submit when under the max', async () => {
    stubFetch(makeRun({ orders: [{ name: 'Bob', order: 'Burrito' }] }))
    const user = userEvent.setup()
    renderCollect()
    await openSocket()

    // Wait for the form to be present (run has loaded).
    const nameInput = await screen.findByPlaceholderText('Enter your name here')
    await user.type(nameInput, 'Dave')
    await user.type(screen.getByPlaceholderText('Enter your order here'), 'Nachos')
    await user.click(screen.getByRole('button', { name: /submit/i }))

    const ws = MockWebSocket.latest()
    await waitFor(() => expect(ws.send).toHaveBeenCalledTimes(1))
    expect(JSON.parse(ws.send.mock.calls[0][0])).toEqual({
      name: 'Dave',
      order: 'Nachos',
      orderId: ORDER_ID,
    })
  })
})
