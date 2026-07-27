import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Dev-mode only: navoro's Go API server (backend/dbexplorer/httpserver.go)
// always binds to 9401 first when free (see startHTTPServer). Proxying here
// gives real hot-reload via `vite`/`wails3 dev` while API calls still reach
// the real backend — see main.go's NAVORO_DEV flag.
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
