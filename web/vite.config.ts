import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// During development the Go service answers the API calls.
export default defineConfig({
  plugins: [react()],
  server: { proxy: { '/api': 'http://localhost:9000' } },
})
