import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import Home from '../src/components/Home'

describe('Home', () => {
  it('offers to create a run, linking to the create form', () => {
    render(
      <MemoryRouter>
        <Home />
      </MemoryRouter>
    )

    expect(screen.getByRole('link', { name: /create an order run/i })).toHaveAttribute('href', '/create')
  })

  it('offers to join a run by code', () => {
    render(
      <MemoryRouter>
        <Home />
      </MemoryRouter>
    )

    expect(screen.getByRole('heading', { name: /join an order run/i })).toBeInTheDocument()
    expect(screen.getByLabelText(/order code/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /join/i })).toBeInTheDocument()
  })
})
