import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// The built dashboard is embedded in the vivat binary (internal/webui/dist).
// In dev, `npm run dev` proxies /api to a locally running `vivat serve
// --no-auth` (default address 127.0.0.1:11435) so the page hot-reloads while
// you work on it.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:11435',
      },
    },
  },
});
