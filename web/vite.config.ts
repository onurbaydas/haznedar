import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// `npm run dev` proxies the API to a running daemon (HAZNEDAR_URL, default https://localhost:8421).
// `npm run build:demo` (HAZNEDAR_DEMO=1) builds the online demo into dist-demo: no daemon, recorded
// answers (src/lib/demo.ts), relative paths so it works under any folder of a static site.
const demo = process.env.HAZNEDAR_DEMO === '1'
export default defineConfig({
  plugins: [svelte()],
  define: { __DEMO__: JSON.stringify(demo) },
  base: demo ? './' : '/',
  build: { outDir: demo ? 'dist-demo' : 'dist', emptyOutDir: demo, assetsDir: 'assets', sourcemap: false },
  server: {
    proxy: { '/api': { target: process.env.HAZNEDAR_URL || 'https://localhost:8421', secure: false, changeOrigin: true } },
  },
  test: { environment: 'node' },
})
