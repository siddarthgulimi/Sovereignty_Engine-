import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Build output goes straight into the Go embed folder.
export default defineConfig({
  plugins: [react()],
  build: { outDir: '../backend/internal/webui/dist', emptyOutDir: true, chunkSizeWarningLimit: 900 },
  server: { proxy: { '/api': 'http://127.0.0.1:8790' } },
})
