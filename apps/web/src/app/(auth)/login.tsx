// app/src/app/((auth))/login.tsx
import { createFileRoute, redirect } from "@tanstack/react-router";
import { z } from "zod";
import { ApiClientError } from "@/lib/api";
import { resolveAuthToken } from "@/features/auth/auth.guard";
import { hasAccountChanged } from "@/features/auth/auth.refresh-lock";
import { LoginPage } from "@/features/auth/components";

// `next` di-set oleh guard (_application)/route.tsx; dikonsumsi LoginForm untuk redirect balik.
const LoginSearchSchema = z.object({
  // Tujuan redirect setelah login (open-redirect guard di LoginForm, lihat §10.9).
  next: z.string().optional(),
  // Alasan redirect paksa: "inactive" (requireActive 403), "rate_limited" (bootstrap
  // refresh kena 429 — bukan logout beneran), "account_changed" (cookie refresh milik akun lain, tab berhenti di login)
  // → banner di LoginPage. Nilai enum, bukan URL (FS04).
  notice: z.enum(["inactive", "rate_limited", "account_changed"]).optional(),
});

export const Route = createFileRoute("/(auth)/login")({
  ssr: false, // redirect-away-if-(auth)ed butuh cek token client-side (refresh dari cookie di browser)
  validateSearch: LoginSearchSchema,
  beforeLoad: async ({ context, search }) => {
    // Datang karena sesi non-aktif (account di-suspend mid-sesi): JANGAN bounce ke "/".
    // BE `refresh` TIDAK cek status → resolveAuthToken tetap dapat token → tanpa guard ini
    // terjadi loop redirect /login ↔ / (me 401 vs refresh 200). Tampilkan banner saja.
    if (search.notice === "inactive") return;
    // Another tab signed in as another account: the cookie is valid, but this tab must not become that account. No
    // refresh call and no redirect; `hasAccountChanged` covers the in-page redirect that runs before the hard load.
    if (search.notice === "account_changed" || hasAccountChanged(context.store)) return;
    // Sudah login (token in-memory ATAU cookie refresh valid di SSR) → ke Dashboard.
    let token: string | null;
    try {
      token = await resolveAuthToken(context.store);
    } catch (err) {
      // Rate-limited bootstrap — stay on login as-is, don't throw past this route.
      if (err instanceof ApiClientError && err.status === 429) return;
      throw err;
    }
    if (token) throw redirect({ to: "/" });
  },
  component: LoginPage,
});
