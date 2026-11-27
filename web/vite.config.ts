import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  base: '/opera/',
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: {
      '/opera/api': {
        target: 'http://localhost:8081',
        rewrite: (p) => p.replace(/^\/opera/, '')
      },
      '/api': 'http://localhost:8081'
    }
  }
})
