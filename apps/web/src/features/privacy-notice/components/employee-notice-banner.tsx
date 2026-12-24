import { Link, useRouterState } from "@tanstack/react-router";
import { ShieldAlert } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { isNoticePending } from "../notice-pending";
import { useMePrivacyNotice } from "../use.privacy-notice";

const NOTICE_PATH = "/me/privacy-notice";

/**
 * The banner in the banner slot of the employee shell (privacy-notice ui.md → Employee shell banner, BR31, P-AC40). It
 * follows `compliant`: it shows when the account has an employee, `required` is true, and `compliant` is false. It has no
 * dismiss action. A failed or pending read shows nothing, so a page never waits for it. The page itself has the button,
 * so the banner hides there.
 */
export function EmployeeNoticeBanner() {
    const { data } = useMePrivacyNotice();
    const pathname = useRouterState({ select: (state) => state.location.pathname });

    if (!isNoticePending(data)) return null;
    if (pathname.replace(/\/$/, "") === NOTICE_PATH) return null;

    return (
        <Alert variant="warning" role="alert" data-testid="privacy-notice-banner">
            <ShieldAlert aria-hidden="true" />
            <AlertDescription>
                <p>Ada pemberitahuan privasi baru yang perlu Anda baca.</p>
                <Link to={NOTICE_PATH} className="mt-1 inline-block text-sm font-medium underline underline-offset-2">
                    Baca Sekarang
                </Link>
            </AlertDescription>
        </Alert>
    );
}
