import { AlertTriangle, CircleCheck, ShieldCheck, UserX } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { apiErrorCode } from "@/lib/api-error";
import type { ResponseMePrivacyNoticeDTO } from "@/lib/contract-types";
import { formatCalendarDate, ParseDate } from "@/lib/utils";
import { useActionPrivacyNoticeAcknowledge, useMePrivacyNotice } from "../use.privacy-notice";

type NoticeVersion = NonNullable<ResponseMePrivacyNoticeDTO["version"]>;

// `grace_ends_on` is a calendar day (`YYYY-MM-DD`): shown without a time zone shift.
const dueDateLabel = (date: string): string => formatCalendarDate(new Date(date));

const NOTHING_REQUIRED = "Tidak ada pemberitahuan baru yang perlu Anda baca.";

// The text is plain: React escapes it, and `whitespace-pre-wrap` keeps the line breaks (P-AC31).
function NoticeText({ version, acknowledgedAt }: { version: NoticeVersion; acknowledgedAt: string | null }) {
    return (
        <>
            <header className="flex flex-col gap-2 rounded-md bg-card p-4 shadow-card">
                <h2 className="text-lg leading-snug font-semibold break-words">{version.title}</h2>
                <p className="text-xs text-muted-foreground">
                    Versi {version.version_no} | Diterbitkan {ParseDate(version.published_at)}
                </p>
                {acknowledgedAt !== null && (
                    <p className="flex items-start gap-1.5 text-sm font-medium text-success">
                        <CircleCheck className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                        <span className="min-w-0">
                            Pemberitahuan versi {version.version_no} sudah Anda akui pada {ParseDate(acknowledgedAt)}.
                        </span>
                    </p>
                )}
            </header>
            <p className="rounded-md bg-card p-4 text-sm break-words whitespace-pre-wrap shadow-card">{version.body}</p>
        </>
    );
}

/**
 * `/me/privacy-notice` of the employee shell (privacy-notice ui.md → Page, mobile only). The button shows only when
 * `required` is true and `compliant` is false (BR15, P-AC21). The grace state has an `Alert` and neither a button nor
 * the shell banner (BR11, P-AC16). The request sends `version_id` and `content_hash` of the shown version (BR12).
 */
export function EmployeeNoticePage() {
    usePageTitle("Pemberitahuan Privasi");
    const { data, isLoading, isError, refetch } = useMePrivacyNotice();
    const { acknowledge } = useActionPrivacyNoticeAcknowledge();

    if (isLoading) {
        return (
            <div data-testid="employee-notice-skeleton" className="attendance-surface flex flex-col gap-3 rounded-md bg-card p-4 shadow-card">
                <Skeleton className="h-6 w-2/3" />
                <Skeleton className="h-4 w-1/2" />
                <Skeleton className="h-40 w-full" />
            </div>
        );
    }

    if (isError || !data) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
                <p className="text-sm font-semibold">Pemberitahuan privasi gagal dimuat.</p>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Muat lagi
                </Button>
            </div>
        );
    }

    // P-AC13, P-AC20: an account with no employee has no notice and no button.
    if (!data.applicable) {
        return (
            <div className="flex flex-col items-center gap-2 py-10 text-center">
                <UserX className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm text-muted-foreground">Akun ini tidak terhubung ke karyawan.</p>
            </div>
        );
    }

    const { version } = data;
    const mustAcknowledge = data.required && !data.compliant;
    const acknowledgedAt = acknowledge.data?.acknowledged_at ?? data.acknowledged_at;
    // P-AC35: a 200 repeat is the same success as a 201.
    const justDone = acknowledge.isSuccess;
    // P-AC21, P-AC36: another version is current now. The hook already reloaded the status; the page says so.
    const stale = apiErrorCode(acknowledge.error) === "VERSION_NOT_CURRENT";
    // Grace (BR11): the API names the first date with `compliant` false, and only while the grace makes the employee
    // compliant. D = 0 has no date, so no reminder state exists (P-AC39).
    // A compliant employee with no date is not in grace: for example a newer minor version is current and the
    // required version is met. That case needs no reminder.
    const graceEndsOn = data.grace_ends_on;
    const inGrace = data.required && data.compliant && data.acknowledged_at === null && graceEndsOn !== null && !justDone;

    return (
        <div className="attendance-surface flex min-h-full flex-col gap-4">
            {stale && (
                <Alert variant="warning" role="alert">
                    <AlertTriangle aria-hidden="true" />
                    <AlertDescription>Pemberitahuan diperbarui. Baca versi terbaru.</AlertDescription>
                </Alert>
            )}

            {justDone && acknowledgedAt !== null && (
                <Alert role="status">
                    <ShieldCheck aria-hidden="true" />
                    <AlertDescription>Terima kasih. Pengakuan Anda tercatat pada {ParseDate(acknowledgedAt)}.</AlertDescription>
                </Alert>
            )}

            {inGrace && version !== null && graceEndsOn !== null && (
                <Alert role="status">
                    <AlertTriangle aria-hidden="true" />
                    <AlertDescription>
                        Pemberitahuan versi {version.version_no} mulai wajib diakui pada {dueDateLabel(graceEndsOn)}.
                    </AlertDescription>
                </Alert>
            )}

            {!data.required && data.acknowledged_at === null && version !== null && (
                <p className="text-sm text-muted-foreground">{NOTHING_REQUIRED}</p>
            )}
            {!data.required && data.acknowledged_at === null && version === null && (
                <div className="flex flex-col items-center gap-2 py-10 text-center">
                    <ShieldCheck className="size-6 text-muted-foreground" aria-hidden="true" />
                    <p className="text-sm text-muted-foreground">{NOTHING_REQUIRED}</p>
                </div>
            )}

            {version !== null && <NoticeText version={version} acknowledgedAt={justDone || mustAcknowledge ? null : data.acknowledged_at} />}

            {mustAcknowledge && version !== null && !justDone && (
                <div className="sticky -bottom-4 -mx-4 -mb-4 mt-auto border-t border-border bg-background p-4">
                    <Button
                        type="button"
                        className="h-auto min-h-12 w-full rounded-md py-2 text-base whitespace-normal"
                        disabled={acknowledge.isPending}
                        onClick={() => acknowledge.mutate({ version_id: version.id, content_hash: version.content_hash })}
                    >
                        {acknowledge.isPending ? "Menyimpan..." : "Saya Sudah Membaca dan Memahami"}
                    </Button>
                </div>
            )}
        </div>
    );
}
