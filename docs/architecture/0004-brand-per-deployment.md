# 0004 Brand per deployment

## Context

ERP has no built-in brand (`docs/product-context.md` → Product Identity). One repo serves
several deployments, for example Mandalika and Flamboyan. Each deployment has its own
installation and its own database, and shows one brand. Before this record, the web app
hard-coded "Mandalika" in the shell and "ERP SYSTEM" in every print header.

## Decision

- The web app reads the brand name from the build-time env var `VITE_BRAND_NAME`
  (`apps/web/.env.example`).
- One module owns the brand: `apps/web/src/lib/brand.ts`. It trims the value and falls back to
  the neutral name `ERP`.
- Every brand string comes from `brand`: the tab title, the page title default, the sidebar,
  the topbar, the login page, the dashboard subtitle, and the print headers.
- Print builders escape the brand name like every other interpolated value (FS03).
- No React context: the value is static per build, and print helpers run outside React.

```mermaid
flowchart LR
    env[".env<br/>VITE_BRAND_NAME"] -->|vite build| brand["src/lib/brand.ts<br/>resolveBrand → brand"]
    brand --> shell["Shell<br/>__root title, page-title,<br/>sidebar, topbar"]
    brand --> auth["Login page"]
    brand --> dash["Dashboard subtitle"]
    brand --> print["Print headers<br/>print-report.ts, PrintReport,<br/>po-print, candidates-print,<br/>forecast-print"]
```

## Update 2026-11-05

The sidebar showed `VITE_BRAND_INITIAL` as a letter mark. Branch `feature/erp-favicon` replaced
the letter mark with the neutral ERP icon (`apps/web/public/favicon.svg`), which is also the
favicon and the app icon. `VITE_BRAND_INITIAL` and `brand.initial` had no reader left and were
removed. Remove the variable from each deployment `.env`; a leftover value has no effect.

## Update 2026-11-18

The web app reads the environment marker from the build-time env var `VITE_APP_ENV`
(`production | staging | development`) through `apps/web/src/lib/app-env.ts` (`resolveAppEnv`,
`appEnv`). Production keeps `favicon.ico` and `favicon.svg` without markers. Staging shows
`favicon-staging.svg`, the `[STAGING] ` tab title prefix, and a `Staging` badge in the topbar
(`EnvironmentBadge`). Local `vite dev` shows `favicon-development.svg` and `[DEV] `, with no badge.
Non-production builds omit the `favicon.ico` link in `apps/web/src/app/__root.tsx`. Most browsers
then show the marked SVG in the tab. `manifest.json` and `apple-touch-icon.png` stay neutral, so
an installed app or a home-screen icon shows no marker.

## Consequences

- A brand change needs a new build and deploy of `apps/web`. No admin screen changes it.
- The environment marker is fixed at build time. Each environment needs its own build of
  `apps/web`. Do not copy a staging build to production.
- The brand is public client configuration (FS05). It holds no secret.
- Several brands in one database are out of scope. That is the open decision on organization
  or tenant isolation in `AGENTS.md`.
- The localStorage key `flamboyan.sidebar.collapsed` keeps its name. A rename would reset each
  user's sidebar state. It is not visible to users.

## Revisit when

- A brand must change without a rebuild: move the source of `brand` to an API read. Callers
  stay the same.
- The logo and the favicon join the brand. Until then, every deployment uses the neutral ERP
  mark (2026-11-05 update), tinted per environment in non-production builds (2026-11-18 update).
- Print documents need company details (address, tax ID).
