import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const proxy = {
  '/local': {
    target: process.env.CKKS_CLIENT_URL || 'http://127.0.0.1:3000',
    // Preserve the browser-facing Host so the Go client can verify Origin.
    changeOrigin: false,
  },
}

export default defineConfig({
  server: { proxy },
  preview: { proxy },
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
})
