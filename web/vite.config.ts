import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { viteSingleFile } from 'vite-plugin-singlefile'
import { chrome84CssPlugin } from './scripts/convert-oklch.mjs'

export default defineConfig({
  esbuild: { target: 'chrome84' },
  optimizeDeps: { esbuildOptions: { target: 'chrome84' } },
  plugins: [react(), tailwindcss(), chrome84CssPlugin(), viteSingleFile()],
  build: { target: 'chrome84', cssCodeSplit: false, assetsInlineLimit: 100000000 },
  server: { proxy: { '/api': { target: 'http://127.0.0.1:8080', changeOrigin: false }, '/files': { target: 'http://127.0.0.1:8080', changeOrigin: false } } },
  test: { environment: 'jsdom' },
})
