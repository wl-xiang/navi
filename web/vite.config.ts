import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { viteSingleFile } from 'vite-plugin-singlefile'

export default defineConfig({
  plugins: [react(), tailwindcss(), viteSingleFile()],
  build: { target: 'es2022', cssCodeSplit: false, assetsInlineLimit: 100000000 },
  server: { proxy: { '/api': { target: 'http://127.0.0.1:8080', changeOrigin: false }, '/files': { target: 'http://127.0.0.1:8080', changeOrigin: false } } },
  test: { environment: 'jsdom' },
})
