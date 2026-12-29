/// <reference types="vitest/config" />
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  // The client calls the API with relative URLs (config.ts). In development,
  // forward them to the Go server, as nginx does in Docker (docker/nginx.conf).
  server: {
    proxy: {
      '/api': 'http://localhost:8000',
      '/ws': { target: 'ws://localhost:8000', ws: true },
    },
  },
  test: {
    // Component tests need a DOM; jsdom provides one under Node.
    environment: 'jsdom',
    // Expose describe/it/expect globally so tests don't import them.
    globals: true,
    // Registers @testing-library/jest-dom matchers and cleans up the DOM
    // between tests.
    setupFiles: './tests/setup.ts',
  },
})
