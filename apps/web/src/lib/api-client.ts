import { hc } from "hono/client";
import type { AppType } from "@hris/api/client";

// Base "/" — routes carry their own /api/* prefix and vite proxies /api → :3000
// (see apps/web/vite.config.ts). Same-origin keeps auth cookies working.
export const api = hc<AppType>("/");
