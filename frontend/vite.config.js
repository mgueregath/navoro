import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// During development, Vite proxies API requests to the first port tried by
// servePort in backend/httpserver.go.
const API_PROXY_TARGET = 'http://127.0.0.1:9401'

export default defineConfig({
  plugins: [react()],
  server: {
    host: '127.0.0.1',
    proxy: {
      '/vault-api': API_PROXY_TARGET,
      '/connections-api': API_PROXY_TARGET,
      '/db-api': API_PROXY_TARGET,
      '/kv-api': API_PROXY_TARGET,
      '/ddl-api': API_PROXY_TARGET,
      '/obs-api': API_PROXY_TARGET,
    },
  },
})
