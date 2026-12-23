import { writeFileSync } from 'node:fs'
import tailwindcss from '@tailwindcss/vite'
import { tanstackStart } from '@tanstack/react-start/plugin/vite'
import viteReact from '@vitejs/plugin-react'
import { defineConfig, type Plugin } from 'vite'

/** Notes which packages end up in the browser's files, so scripts/notices.mjs
 * can list their licenses. */
function bundledPackages(): Plugin {
  return {
    name: 'bundled-packages',
    apply: 'build',
    applyToEnvironment: (env) => env.name === 'client',
    generateBundle(_, bundle) {
      const dirs = new Set<string>()
      for (const file of Object.values(bundle)) {
        if (file.type !== 'chunk') continue
        for (const [id, m] of Object.entries(file.modules)) {
          const dir = /^\0?(.*\/node_modules\/(?:@[^/]+\/)?[^/]+)\//.exec(id)?.[1]
          if (dir && m.renderedLength > 0) dirs.add(dir)
        }
      }
      writeFileSync(new URL('./node_modules/.bundled-packages.json', import.meta.url), JSON.stringify([...dirs].sort()))
    },
  }
}

// The UI is built as a static single-page app (SPA mode) so the Go binary can
// embed and serve it: no Node server is needed at runtime.
export default defineConfig({
  server: {
    port: 3000,
    // The What's new page is made from the changelog, one folder up.
    fs: { allow: ['.', '../CHANGELOG.md'] },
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
    bundledPackages(),
  ],
})
