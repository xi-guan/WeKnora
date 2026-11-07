import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: Number(process.env.UI_PORT || 5180),
    strictPort: true,
    proxy: {
      '/api': {
        target: process.env.VITE_DEV_PROXY_TARGET || `http://localhost:${process.env.APP_PORT || 8080}`,
        changeOrigin: true,
        // the answer stream stays open for minutes; heartbeats come every 10 s
        proxyTimeout: 600_000,
        timeout: 600_000,
      },
    },
  },
})
