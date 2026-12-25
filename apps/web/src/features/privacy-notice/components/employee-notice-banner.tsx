import { Link, useRouterState } from "@tanstack/react-router";
import { ShieldAlert, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { isNoticePending } from "../notice-pending";
import { useMePrivacyNotice } from "../use.privacy-notice";

const NOTICE_PATH = "/me/privacy-notice";
const EXIT_ANIMATION = "shell-alert-out";

/**
 * The alert that floats over the pages of the employee shell (privacy-notice ui.md → Employee shell banner, BR31, P-AC40). It
 * follows `compliant`: it shows when the account has an employee, `required` is true, and `compliant` is false. It lies on
 * the page head, so "Tutup" hides it until the app loads again or a newer version is required (AC166). A failed or pending read shows nothing, so a page never waits for it. The page itself has the button,
 * so the banner hides there.
 */
export function EmployeeNoticeBanner() {
    const { data } = useMePrivacyNotice();
    const pathname = useRouterState({ select: (state) => state.location.pathname });
    // Memory only: the alert must come back on the next load.
    const [closedVersion, setClosedVersion] = useState<string | null>(null);
    // The version that "Tutup" was pressed for. A version that arrives during the exit animation stays visible.
    const [closingVersion, setClosingVersion] = useState<string | null>(null);
    const alertRef = useRef<HTMLDivElement>(null);
    const requiredVersion = data?.required_version_id ?? null;
    const closing = closingVersion !== null && closingVersion === requiredVersion;
    // Without an exit animation (reduced motion) no end event comes, so the alert goes away at once.
    // A cancelled animation (reduced motion switched on, or the alert hidden) ends with `animationcancel`, not `animationend`.
    useEffect(() => {
        const alert = alertRef.current;
        if (closingVersion === null || !alert) return;
        const finish = () => {
            setClosingVersion(null);
            setClosedVersion(closingVersion);
        };
        const animation = getComputedStyle(alert).animationName;
        if (!animation || animation === "none") return finish();
        const onEnd = (event: AnimationEvent) => {
            // Only the exit animation ends the close: a cancelled entry animation must not remove the alert early.
            if (event.target === alert && event.animationName === EXIT_ANIMATION) finish();
        };
        alert.addEventListener("animationend", onEnd);
        alert.addEventListener("animationcancel", onEnd);
        return () => {
            alert.removeEventListener("animationend", onEnd);
            alert.removeEventListener("animationcancel", onEnd);
        };
    }, [closingVersion]);

    if (!isNoticePending(data)) return null;
    if (pathname.replace(/\/$/, "") === NOTICE_PATH) return null;
    if (closedVersion !== null && closedVersion === requiredVersion) return null;

    return (
        <Alert
            ref={alertRef}
            variant="warning"
            role="alert"
            data-testid="privacy-notice-banner"
            data-state={closing ? "closed" : "open"}
            className="shell-alert bg-card pr-12 shadow-elevated"
        >
            <ShieldAlert aria-hidden="true" />
            <AlertDescription>
                <p className="[overflow-wrap:anywhere]">Ada pemberitahuan privasi baru yang perlu Anda baca.</p>
                <Link to={NOTICE_PATH} className="-mb-2 inline-flex min-h-11 items-center text-sm font-medium underline underline-offset-2">
                    Baca Sekarang
                </Link>
            </AlertDescription>
            <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label="Tutup"
                className="absolute top-0.5 right-0.5 size-11 text-muted-foreground"
                onClick={() => setClosingVersion(requiredVersion)}
            >
                <X aria-hidden="true" />
            </Button>
        </Alert>
    );
}
