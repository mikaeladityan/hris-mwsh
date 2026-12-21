import { defineConfig } from 'vite'
import { devtools } from '@tanstack/devtools-vite'

import { tanstackStart } from '@tanstack/react-start/plugin/vite'

import viteReact from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { nitro } from 'nitro/vite'

// The dev server forwards nothing to the Go API (ADR 0033, X2, BR6): the browser calls only the BFF (server functions
// and the `/api/files/*` server routes of this app). Only the server of this app reaches the API, through `API_URL`.
const config = defineConfig({
  resolve: { tsconfigPaths: true },
  plugins: [
    devtools(),
    nitro({
      rollupConfig: { external: [/^@sentry\//] },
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
