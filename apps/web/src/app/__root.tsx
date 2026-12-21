import { HeadContent, Scripts, createRootRouteWithContext } from '@tanstack/react-router'
import { TanStackRouterDevtoolsPanel } from '@tanstack/react-router-devtools'
import { TanStackDevtools } from '@tanstack/react-devtools'
import type { QueryClient } from '@tanstack/react-query'
import type { jotaiStore } from '@/lib/store'
import "@fontsource/poppins/400.css"
import "@fontsource/poppins/500.css"
import "@fontsource/poppins/600.css"
import "@fontsource/poppins/700.css"

import { RootProvider } from '@/components/providers'
import { appEnv } from '@/lib/app-env'
import { brand } from '@/lib/brand'
import appCss from '../styles.css?url'

export interface RouterContext {
  queryClient: QueryClient
  store: typeof jotaiStore
}

export const Route = createRootRouteWithContext<RouterContext>()({
  head: () => ({
    meta: [
      {
        charSet: 'utf-8',
      },
      {
        name: 'viewport',
        content: 'width=device-width, initial-scale=1',
      },
      // Browser translation replaces React text nodes and crashes later updates (removeChild).
      {
        name: 'google',
        content: 'notranslate',
      },
      {
        // The page title sets the browser title after hydration (PageTitleProvider); this is the first paint only.
        title: `${appEnv.titlePrefix}${brand.name}`,
      },
    ],
    links: [
      {
        rel: 'stylesheet',
        href: appCss,
      },
      ...(appEnv.isProduction
        ? [{ rel: 'icon', href: '/favicon.ico', sizes: '48x48' }]
        : []),
      { rel: 'icon', href: appEnv.faviconSvg, type: 'image/svg+xml' },
      { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
      { rel: 'manifest', href: '/manifest.json' },
    ],
  }),
  shellComponent: RootDocument,
})

function RootDocument({ children }: { children: React.ReactNode }) {
  return (
    <html lang="id" translate="no" suppressHydrationWarning className="overflow-hidden">
      <head>
        <HeadContent />
      </head>
      <body>
        <RootProvider>{children}</RootProvider>
        <TanStackDevtools
          config={{
            position: 'bottom-right',
          }}
          plugins={[
            {
              name: 'Tanstack Router',
              render: <TanStackRouterDevtoolsPanel />,
            },
          ]}
        />
        <Scripts />
      </body>
    </html>
  )
}
