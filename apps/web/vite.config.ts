import { fileURLToPath } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'
import manifest from './package.json' with { type: 'json' }

const root = fileURLToPath(new URL('../..', import.meta.url))
const api = process.env.API_TARGET ?? 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  define: { __APP_VERSION__: JSON.stringify(manifest.version) },
  resolve: { alias: { '@shared': `${root}/packages/shared` } },
  server: {
    fs: { allow: [root] },
    // The browser must see one origin, because the session is a same-site cookie.
    proxy: { '/api': { target: api, changeOrigin: false } },
  },
  test: { include: ['src/**/*.test.{ts,tsx}'] },
})
