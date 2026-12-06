import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// `npm run dev` proxies the API to a running daemon (HAZNEDAR_URL, default https://localhost:8421).
export default defineConfig({
  plugins: [svelte()],
  build: { outDir: 'dist', emptyOutDir: false, assetsDir: 'assets', sourcemap: false },
  server: {
    proxy: { '/api': { target: process.env.HAZNEDAR_URL || 'https://localhost:8421', secure: false, changeOrigin: true } },
  },
  test: { environment: 'node' },
})
