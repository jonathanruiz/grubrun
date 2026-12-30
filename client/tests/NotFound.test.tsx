import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import NotFound from '../src/components/NotFound'

describe('NotFound', () => {
  it('says the page was not found and links back home', () => {
    render(
      <MemoryRouter>
        <NotFound />
      </MemoryRouter>
    )

    expect(screen.getByRole('heading', { name: /page not found/i })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /back to home/i })).toHaveAttribute('href', '/')
  })

  it('shows a custom title and message when given', () => {
    render(
      <MemoryRouter>
        <NotFound title="Order run not found" message="No run with that code." />
      </MemoryRouter>
    )

    expect(screen.getByRole('heading', { name: /order run not found/i })).toBeInTheDocument()
    expect(screen.getByText('No run with that code.')).toBeInTheDocument()
    expect(screen.queryByText(/page not found/i)).not.toBeInTheDocument()
  })
})
