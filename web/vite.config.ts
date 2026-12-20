import { defineConfig } from 'vite'
import { tanstackStart } from '@tanstack/react-start/plugin/vite'
import viteReact from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// The UI is built as a static single-page app (SPA mode) so the Go binary can
// embed and serve it: no Node server is needed at runtime.
export default defineConfig({
  server: {
    port: 3000,
    // `timecodin serve` on :8080 handles the API during development.
    proxy: { '/api': process.env.TIMECODIN_API ?? 'http://127.0.0.1:8080' },
  },
  resolve: { tsconfigPaths: true },
  plugins: [
    tanstackStart({
      spa: { enabled: true },
    }),
    // react's vite plugin must come after start's vite plugin
    viteReact(),
    tailwindcss(),
  ],
})
