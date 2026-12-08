import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    // The Wails webview serves modules from wails.localhost. Connect HMR
    // directly to Vite instead of deriving the socket URL from that origin.
    ws: {
      host: '127.0.0.1',
      clientPort: 5173,
    },
  },
  build: {
    // The large chart runtime is checked separately after the build. This
    // warning remains a safeguard for other unexpectedly large chunks.
    chunkSizeWarningLimit: 1600,
  },
})
