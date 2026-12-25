import { createFileRoute, Outlet, redirect, useMatch } from "@tanstack/react-router";
import { useHydrateAtoms } from "jotai/utils";
import { EmployeeBell } from "@/components/employee-shell/bell";
import { EmployeeShell } from "@/components/employee-shell/employee-shell";
import { useAuthQuery } from "@/features/auth/use.auth";
import { EmployeeNoticeBanner } from "@/features/privacy-notice/components/employee-notice-banner";
import { resolveShell, shellRedirect, userDataHeaders } from "@/features/auth/auth.shell";
import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";
import { jotaiStore } from "@/lib/store";

export const Route = createFileRoute("/(employee)")({
  // The employee shell shares the session, CSRF, and CSP of the backoffice (ADR 0039 §3). Both shells run the same
  // guard code. The guard is UX only; every server function checks its own session (BR4).
  beforeLoad: async ({ context, location }): Promise<undefined> => {
    const outcome = await resolveShell(context.store, context.queryClient, location.pathname);
    if (outcome !== "ready") throw redirect(shellRedirect(outcome, location.href));
    return undefined;
  },
  // Pages with user data are not stored in a shared cache (BR29).
  headers: userDataHeaders,
  component: EmployeeLayout,
});

function EmployeeLayout() {
  // Same hydration as the backoffice shell: the browser store takes the user from the dehydrated query cache.
  const { user } = useAuthQuery();
  useHydrateAtoms(new Map<typeof currentUserAtom, AuthUser>(user ? [[currentUserAtom, user]] : []), { store: jotaiStore });

  // Beranda starts with a dark panel, and the head of the shell lies on it (AC161).
  const isHome = useMatch({ from: "/(employee)/me/home", shouldThrow: false }) !== undefined;

  // The bell opens `/me/notifications` (BR35). The privacy notice banner (BR31) fills the banner slot.
  return (
    <EmployeeShell overlayHead={isHome} bell={<EmployeeBell />} banner={<EmployeeNoticeBanner />}>
      <Outlet />
    </EmployeeShell>
  );
}
