import { ApiClientError } from "@/lib/api-error";
import type { PrintReportIdentity } from "@/lib/utils/print-report";
import { printTableReport, renderTableReport } from "@/lib/utils/table-report";
import type { ResponseTableReportDTO } from "@hris/shared/report/report.schema";

// The host page is apps/web/public/print-host.html; protocol in docs/plans/2026-10-28-print-popup-low-spec-render.md N2.
const HOST_PATH = "/print-host.html";
const READY_TIMEOUT_MS = 15_000;
const BLOCKED_CHECK_MS = 1_500;
const RECEIPT_TIMEOUT_MS = 10_000;
const BLOCKED_MESSAGE = "Pop-up diblokir browser. Izinkan pop-up untuk situs ini, lalu klik tombol cetak lagi.";
const UNRESPONSIVE_MESSAGE = "Tab cetak tidak merespons. Tutup tab cetak, lalu klik tombol cetak lagi. Jika berulang, hubungi admin.";
const HOST_TIMEOUT_MESSAGE = "Waktu menyiapkan laporan habis. Persempit filter atau coba lagi.";
const UNSUPPORTED_MESSAGE = "Browser tidak mendukung cetak. Perbarui browser lalu coba lagi.";

type Render = (report: ResponseTableReportDTO, preparedBy?: PrintReportIdentity) => string;
type Loaded = { html: string } | { error: unknown };

const messageType = (data: unknown): unknown => (typeof data === "object" && data !== null && "type" in data ? data.type : undefined);

/**
 * noopener makes window.open return null, so the open result says nothing. A print tab that opens,
 * even slowly, hides this tab; a print window (Shift+click) takes the focus. A blocked popup does
 * neither. So the popup counts as blocked only when this tab had the focus at the click and was never
 * hidden and never lost the focus in the next 1.5 s; the user may return here before the check
 * (plan N7, CODE r3 F2, CODE r4 F5). Call it in the click task, before any await.
 */
const blockedPopup = (ready: Promise<void>): Promise<"blocked"> => new Promise((resolve) => {
    let opened = document.visibilityState !== "visible" || !document.hasFocus();
    const onVisibilityChange = (): void => {
        if (document.visibilityState !== "visible") opened = true;
    };
    const onBlur = (): void => {
        opened = true;
    };
    const stop = (): void => {
        clearTimeout(timer);
        document.removeEventListener("visibilitychange", onVisibilityChange);
        window.removeEventListener("blur", onBlur);
    };
    document.addEventListener("visibilitychange", onVisibilityChange);
    window.addEventListener("blur", onBlur);
    const timer = setTimeout(() => {
        stop();
        if (!opened) resolve("blocked");
    }, BLOCKED_CHECK_MS);
    void ready.then(stop);
});

/** Message for a print that did not start: the print host error, else a generic one. */
export const printFailureMessage = (error: unknown): string =>
    error instanceof Error ? error.message : "Gagal menyiapkan cetak. Coba lagi.";

const canUsePrintHost = (): boolean => typeof BroadcastChannel === "function" && typeof globalThis.crypto?.randomUUID === "function";

const within = <T>(promise: Promise<T>, ms: number): Promise<T | "timeout"> => new Promise((resolve) => {
    const timer = setTimeout(() => resolve("timeout"), ms);
    void promise.then((value) => {
        clearTimeout(timer);
        resolve(value);
    });
});

/**
 * Prints a full HTML document in a noopener host tab (L057): a new tab, and the print dialog opens there
 * without pausing the ERP tab. It has no popup fallback; a browser without the host APIs gets an error
 * (wo-single-approval AC47). Call it in the click task, before any await.
 */
export async function printHtmlInHost(load: () => Promise<string>): Promise<void> {
    if (!canUsePrintHost()) throw new ApiClientError(0, UNSUPPORTED_MESSAGE);
    const jobId = crypto.randomUUID();
    const channel = new BroadcastChannel(`erp-print:${jobId}`);
    let markReady = (): void => undefined;
    let markExpired = (): void => undefined;
    let markReceived = (): void => undefined;
    const ready = new Promise<void>((resolve) => { markReady = resolve; });
    const expired = new Promise<"expired">((resolve) => { markExpired = () => resolve("expired"); });
    const received = new Promise<"received">((resolve) => { markReceived = () => resolve("received"); });
    let acked = false;
    channel.onmessage = (event: MessageEvent<unknown>) => {
        const type = messageType(event.data);
        if (type === "ready" && !acked) {
            acked = true;
            channel.postMessage({ type: "ack" });
            markReady();
        } else if (type === "received") markReceived();
        else if (type === "expired") markExpired();
    };
    window.open(`${HOST_PATH}#${jobId}`, "_blank", "noopener");
    const loading: Promise<Loaded> = load().then((html) => ({ html }), (error: unknown) => ({ error }));
    let hostWaits = false;
    try {
        const opened = await within(Promise.race([ready.then(() => "ready" as const), blockedPopup(ready)]), READY_TIMEOUT_MS);
        if (opened === "blocked") throw new ApiClientError(0, BLOCKED_MESSAGE);
        if (opened === "timeout") throw new ApiClientError(0, UNRESPONSIVE_MESSAGE);
        hostWaits = true;
        const loaded = await Promise.race([loading, expired]);
        if (loaded === "expired") {
            hostWaits = false;
            throw new ApiClientError(0, HOST_TIMEOUT_MESSAGE);
        }
        if ("error" in loaded) throw loaded.error;
        channel.postMessage({ type: "report", html: loaded.html });
        // The host can expire while this tab is busy; only its receipt proves that the report arrived.
        const answer = await within(Promise.race([received, expired]), RECEIPT_TIMEOUT_MS);
        if (answer === "expired") hostWaits = false;
        if (answer !== "received") throw new ApiClientError(0, HOST_TIMEOUT_MESSAGE);
    } catch (error) {
        if (hostWaits) channel.postMessage({ type: "fail" });
        throw error;
    } finally {
        channel.close();
    }
}

/**
 * Same contract as printTableReport, but the report prints in the noopener host tab. Without the host APIs it
 * keeps the popup fallback.
 */
export async function printTableReportInHost(load: () => Promise<ResponseTableReportDTO>, preparedBy?: PrintReportIdentity, render: Render = renderTableReport): Promise<void> {
    if (!canUsePrintHost()) return printTableReport(load, preparedBy, render);
    return printHtmlInHost(async () => {
        const report = await load();
        if (report.total === 0) throw new ApiClientError(0, "Tidak ada data untuk dicetak");
        return render(report, preparedBy);
    });
}
