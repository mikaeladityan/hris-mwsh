// app/src/app/(auth)/login.tsx
import { createFileRoute, redirect } from "@tanstack/react-router";
import { z } from "zod";
import { ApiClientError } from "@/lib/api-error";
import { hasAccountChanged } from "@/features/auth/auth.account-changed";
import { resolveShell, userDataHeaders } from "@/features/auth/auth.shell";
import { LoginPage } from "@/features/auth/components";

// `next` di-set oleh guard (_application)/route.tsx; dikonsumsi LoginForm untuk redirect balik.
const LoginSearchSchema = z.object({
  // Tujuan redirect setelah login (open-redirect guard di LoginForm, lihat §10.9).
  next: z.string().optional(),
  // Alasan redirect paksa: "inactive" (akun non-aktif), "rate_limited", "account_changed" (tab lain masuk sebagai
  // akun lain, tab berhenti di login) → banner di LoginPage. Nilai enum, bukan URL (FS04).
  notice: z.enum(["inactive", "rate_limited", "account_changed"]).optional(),
});

export const Route = createFileRoute("/(auth)/login")({
  // Halaman masuk dirender di SERVER (ADR 0033 §9, BR16). Cookie sesi ikut di request halaman,
  // jadi server menentukan "sudah masuk" sebelum HTML terkirim.
  headers: userDataHeaders,
  validateSearch: LoginSearchSchema,
  beforeLoad: async ({ context, search }) => {
    // Datang karena sesi non-aktif: JANGAN bounce ke "/". Tampilkan banner saja.
    if (search.notice === "inactive") return;
    // Another tab signed in as another account: this tab must not become that account. No redirect;
    // `hasAccountChanged` covers the in-page redirect that runs before the hard load.
    if (search.notice === "account_changed" || hasAccountChanged(context.store)) return;
    // Sudah masuk (cookie sesi valid) → ke Dashboard.
    try {
      if ((await resolveShell(context.store, context.queryClient)) === "ready") throw redirect({ to: "/" });
    } catch (err) {
      // An API error on the sign-in page must not block sign-in: the form stays.
      if (err instanceof ApiClientError) return;
      throw err;
    }
  },
  component: LoginPage,
});
