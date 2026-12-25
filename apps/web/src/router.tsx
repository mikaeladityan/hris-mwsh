import { EMPLOYEE_SCROLL_ID } from '@/components/employee-shell/employee-shell'
import { createRouter as createTanStackRouter, Link } from '@tanstack/react-router'
import { setupRouterSsrQueryIntegration } from '@tanstack/react-router-ssr-query'
import { requestCspNonce } from './lib/csp-nonce'
import { MakeQueryClient } from './lib/query'
import { routeTree } from './routeTree.gen'
import { jotaiStore } from './lib/store'
import { registerAuthHandlers } from './features/auth/auth.handlers'
import { registerAuthCrossTab } from './features/auth/auth.cross-tab'
import { DefaultRouteError } from './components/route-error'
import { RoutePending } from './components/route-pending'

function NotFound() {
  return (
    <div className="flex min-h-[60vh] w-full flex-col items-center justify-center gap-3 text-center">
      <span className="font-mono text-5xl font-bold text-primary">404</span>
      <h1 className="text-xl font-bold tracking-tight text-foreground">Halaman tidak ditemukan</h1>
      <p className="max-w-sm text-sm text-muted-foreground">
        Halaman yang Anda cari tidak tersedia atau telah dipindahkan.
      </p>
      <Link
        to="/"
        className="mt-2 rounded-md bg-primary px-4 py-2 text-sm font-bold text-primary-foreground transition-opacity hover:opacity-90"
      >
        Kembali ke Dashboard
      </Link>
    </div>
  )
}

export function getRouter() {
  const queryClient = MakeQueryClient()
  registerAuthHandlers()

  const router = createTanStackRouter({
    routeTree,
    context: { queryClient, store: jotaiStore },
    // The nonce of the CSP (X6): the inline scripts of Start carry it. The browser reads it from the meta tag.
    ssr: { nonce: requestCspNonce() },
    scrollRestoration: true,
    // The employee shell scrolls its own element, so a new page starts at its head (schedule AC161).
    scrollToTopSelectors: [`#${EMPLOYEE_SCROLL_ID}`],
    defaultPreload: 'intent',
    defaultPreloadStaleTime: 0,
    defaultNotFoundComponent: NotFound,
    defaultErrorComponent: DefaultRouteError,
    // #141: show a pending view after 300 ms and keep it at least 300 ms, so a slow loader never looks ignored.
    defaultPendingComponent: RoutePending,
    defaultPendingMs: 300,
    defaultPendingMinMs: 300,
  })

  setupRouterSsrQueryIntegration({ router, queryClient })

  // Browser only: a logout or a login of another account in another tab ends this tab's session (#387).
  registerAuthCrossTab(jotaiStore, queryClient)

  return router
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof getRouter>
  }
}
