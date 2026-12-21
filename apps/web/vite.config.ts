import { defineConfig } from 'vite'
import { devtools } from '@tanstack/devtools-vite'

import { tanstackStart } from '@tanstack/react-start/plugin/vite'

import viteReact from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { nitro } from 'nitro/vite'

// Same-origin dev proxy for /api/* → backend Hono. It keeps the refresh cookie
// (SameSite=Strict) working while the FE (:3001) and the API (:3000) use different ports.
const apiProxy = { target: 'http://localhost:3000', changeOrigin: true }

const config = defineConfig({
  resolve: { tsconfigPaths: true },
  server: {
    proxy: {
      '/api': apiProxy,
    },
  },
  plugins: [
    devtools(),
    nitro({
      rollupConfig: { external: [/^@sentry\//] },
      // Nitro registers its dev middleware before Vite installs `server.proxy`, and it
      // answers every extensionless path itself. The nitro dev proxy takes /api/** first,
      // so these requests reach the API instead of the TanStack Start renderer.
      devProxy: { '/api/**': apiProxy },
    }),
    tailwindcss(),
    tanstackStart({
      router: {
        routesDirectory: 'app',
      },
    }),
    viteReact(),
  ],
})

export default config
