import { useAtomValue } from "jotai";
import { EmployeeCardSlot } from "@/components/employee-shell/card-slot";
import { InstallCard } from "@/components/employee-shell/install-card";
import { usePageTitle } from "@/components/providers/page-title";
import { FingerprintArcs } from "@/features/attendance/components/fingerprint-arcs";
import { currentUserAtom } from "@/features/auth/auth.store";
import { displayName } from "@/features/auth/profile-name";
import { RequiredCard } from "@/features/me/announcement/components/required-card";
import { isNoticePending } from "@/features/privacy-notice/notice-pending";
import { useMePrivacyNotice } from "@/features/privacy-notice/use.privacy-notice";
import { HomeShortcuts } from "./home-shortcuts";
import { HomeTodayCard } from "./home-today-card";

/**
 * Beranda (`/me/home`, schedule ui.md → Beranda, BR64): the landing page of the employee shell. The dark panel fills the
 * width of the column, and the card of today overlaps it. Each part loads and fails alone.
 */
export function HomePage() {
  usePageTitle("Beranda");
  const user = useAtomValue(currentUserAtom);
  const { data: notice, isPending: noticePending } = useMePrivacyNotice();
  return (
    <div className="attendance-surface flex flex-col gap-5">
      <div>
        {/* The panel starts the page, and the bell of the shell lies on it (AC161). */}
        <div className="relative -mx-4 overflow-hidden bg-hero px-4 pt-5 pb-24 text-hero-foreground">
          <FingerprintArcs />
          <div className="relative flex min-w-0 flex-col gap-0.5 pr-10">
            <h2 className="text-2xl font-semibold tracking-tight break-words">{user ? displayName(user.profile) : ""}</h2>
            {user?.position?.name && (
              <p data-testid="home-position" className="text-sm text-hero-muted">
                {user.position.name}
              </p>
            )}
          </div>
        </div>
        <div className="relative -mt-20">
          <HomeTodayCard />
        </div>
      </div>
      <HomeShortcuts />
      {/* The card waits for the notice, so it never shows and then gives way to the banner (AC154). */}
      <InstallCard blocked={noticePending || isNoticePending(notice)} />
      <EmployeeCardSlot>
        <RequiredCard />
      </EmployeeCardSlot>
    </div>
  );
}
