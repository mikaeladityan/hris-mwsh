/** @vitest-environment jsdom */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseTableReportDTO } from "@/lib/utils/table-report";
import { FakeBroadcastChannel } from "./broadcast-channel.fixtures";

const mocks = vi.hoisted(() => ({ printTableReport: vi.fn() }));
vi.mock("@/lib/utils/table-report", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/lib/utils/table-report")>()),
    printTableReport: mocks.printTableReport,
}));
import { printHtmlInHost, printTableReportInHost } from "@/lib/utils/print-host";

// Print host contract, app side.
const JOB = "0b7c5e1a-3f4d-4c2b-9a8e-1d2f3a4b5c6d";
const report: ResponseTableReportDTO = { title: "Cuti", columns: [{ key: "employee_name", label: "Karyawan" }], rows: [{ employee_name: "Budi" }], total: 1 };
const render = (input: ResponseTableReportDTO) => `<p>${input.title}</p>`;

function deferred<T>() {
    let resolve: (value: T) => void = () => undefined;
    let reject: (error: unknown) => void = () => undefined;
    const promise = new Promise<T>((onResolve, onReject) => { resolve = onResolve; reject = onReject; });
    return { promise, resolve, reject };
}

/** Fake host tab; like the real host, it confirms a report with received unless autoReceive is false. */
function hostTab({ autoReceive = true } = {}) {
    const channel = new FakeBroadcastChannel(`erp-print:${JOB}`);
    const received: unknown[] = [];
    channel.onmessage = (event) => {
        received.push(event.data);
        if (autoReceive && typeof event.data === "object" && event.data !== null && "type" in event.data && event.data.type === "report") channel.postMessage({ type: "received" });
    };
    return { channel, received, ready: () => channel.postMessage({ type: "ready" }) };
}

let visibility: DocumentVisibilityState = "visible";
/** Chrome hides the app tab when it shows the new print tab, and shows it again when the user returns. */
function setTabVisibility(state: DocumentVisibilityState) {
    visibility = state;
    document.dispatchEvent(new Event("visibilitychange"));
}

describe("printTableReportInHost", () => {
    let open: ReturnType<typeof vi.spyOn>;
    beforeEach(() => {
        vi.useFakeTimers();
        FakeBroadcastChannel.reset();
        vi.stubGlobal("BroadcastChannel", FakeBroadcastChannel);
        vi.spyOn(crypto, "randomUUID").mockReturnValue(JOB);
        open = vi.spyOn(window, "open").mockReturnValue(null);
        visibility = "visible";
        vi.spyOn(document, "visibilityState", "get").mockImplementation(() => visibility);
        // The user clicked, so the app tab has the focus at the click.
        vi.spyOn(document, "hasFocus").mockReturnValue(true);
    });
    afterEach(() => {
        vi.useRealTimers();
        vi.unstubAllGlobals();
        vi.restoreAllMocks();
        mocks.printTableReport.mockReset();
    });

    it("opens the host with noopener in the click task and sends ack, then the rendered report", async () => {
        const load = deferred<ResponseTableReportDTO>();
        const result = printTableReportInHost(() => load.promise, undefined, render);
        expect(open.mock.calls).toEqual([[`/print-host.html#${JOB}`, "_blank", "noopener"]]);
        const host = hostTab();
        host.ready();
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }]);
        load.resolve(report);
        await expect(result).resolves.toBeUndefined();
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "report", html: "<p>Cuti</p>" }]);
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(true);
        expect(mocks.printTableReport).not.toHaveBeenCalled();
    });

    it("waits for a late ready before it posts a report that is already loaded", async () => {
        const result = printTableReportInHost(async () => report, undefined, render);
        setTabVisibility("hidden");
        await vi.advanceTimersByTimeAsync(3_000);
        const host = hostTab();
        host.ready();
        await expect(result).resolves.toBeUndefined();
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "report", html: "<p>Cuti</p>" }]);
    });

    it("sends fail after ready when the request failed before ready", async () => {
        const failure = new Error("request failed");
        const result = printTableReportInHost(() => Promise.reject(failure), undefined, render);
        const settled = result.catch((error: unknown) => error);
        await vi.advanceTimersByTimeAsync(1_000);
        const host = hostTab();
        host.ready();
        expect(await settled).toBe(failure);
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "fail" }]);
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(true);
    });

    it("sends fail and rejects an empty report", async () => {
        const result = printTableReportInHost(async () => ({ ...report, rows: [], total: 0 }), undefined, render);
        const settled = result.catch((error: unknown) => error);
        const host = hostTab();
        host.ready();
        expect(await settled).toMatchObject({ message: "Tidak ada data untuk dicetak" });
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "fail" }]);
    });

    it("reports a blocked popup when the app tab stays visible for 1.5 s", async () => {
        const result = printTableReportInHost(async () => report, undefined, render);
        const settled = result.catch((error: unknown) => error);
        await vi.advanceTimersByTimeAsync(1_499);
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(false);
        await vi.advanceTimersByTimeAsync(1);
        expect(await settled).toMatchObject({ message: "Pop-up diblokir browser. Izinkan pop-up untuk situs ini, lalu klik tombol cetak lagi." });
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(true);
    });

    it("prints when ready comes before the blocked check, even while the app tab stays visible", async () => {
        const result = printTableReportInHost(async () => report, undefined, render);
        await vi.advanceTimersByTimeAsync(500);
        const host = hostTab();
        host.ready();
        await expect(result).resolves.toBeUndefined();
        await vi.advanceTimersByTimeAsync(5_000);
        expect(host.received).toEqual([{ type: "ack" }, { type: "report", html: "<p>Cuti</p>" }]);
    });

    it("prints a slow print tab after the user went back to the app tab before 1.5 s (CODE r3 F2)", async () => {
        // Back on the app tab, the page has the focus again.
        vi.spyOn(document, "hasFocus").mockReturnValue(true);
        const result = printTableReportInHost(async () => report, undefined, render);
        await vi.advanceTimersByTimeAsync(100);
        setTabVisibility("hidden");
        await vi.advanceTimersByTimeAsync(900);
        setTabVisibility("visible");
        await vi.advanceTimersByTimeAsync(2_000);
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(false);
        const host = hostTab();
        host.ready();
        await expect(result).resolves.toBeUndefined();
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "report", html: "<p>Cuti</p>" }]);
    });

    it("prints a slow print window that took the focus while the app tab stayed visible (CODE r4 F5)", async () => {
        const result = printTableReportInHost(async () => report, undefined, render);
        await vi.advanceTimersByTimeAsync(100);
        vi.mocked(document.hasFocus).mockReturnValue(false);
        window.dispatchEvent(new Event("blur"));
        await vi.advanceTimersByTimeAsync(2_900);
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(false);
        const host = hostTab();
        host.ready();
        await expect(result).resolves.toBeUndefined();
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "report", html: "<p>Cuti</p>" }]);
    });

    it("does not report a blocked popup when the app tab had no focus at the click", async () => {
        vi.mocked(document.hasFocus).mockReturnValue(false);
        const result = printTableReportInHost(async () => report, undefined, render);
        const settled = result.catch((error: unknown) => error);
        await vi.advanceTimersByTimeAsync(15_000);
        expect(await settled).toMatchObject({ message: "Tab cetak tidak merespons. Tutup tab cetak, lalu klik tombol cetak lagi. Jika berulang, hubungi admin." });
    });

    it("reports an unresponsive print tab after 15 s without ready and does not ack a later ready", async () => {
        const result = printTableReportInHost(async () => report, undefined, render);
        setTabVisibility("hidden");
        const settled = result.catch((error: unknown) => error);
        await vi.advanceTimersByTimeAsync(14_999);
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(false);
        await vi.advanceTimersByTimeAsync(1);
        expect(await settled).toMatchObject({ message: "Tab cetak tidak merespons. Tutup tab cetak, lalu klik tombol cetak lagi. Jika berulang, hubungi admin." });
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(true);
        await vi.advanceTimersByTimeAsync(1_000);
        const host = hostTab();
        host.ready();
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([]);
    });

    it("stops on expired from the host and never posts the late report", async () => {
        const load = deferred<ResponseTableReportDTO>();
        const result = printTableReportInHost(() => load.promise, undefined, render);
        const settled = result.catch((error: unknown) => error);
        const host = hostTab();
        host.ready();
        await vi.advanceTimersByTimeAsync(90_000);
        host.channel.postMessage({ type: "expired" });
        expect(await settled).toMatchObject({ message: "Waktu menyiapkan laporan habis. Persempit filter atau coba lagi." });
        load.resolve(report);
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }]);
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(true);
    });

    it("resolves only after the host confirms receipt", async () => {
        let done = false;
        const result = printTableReportInHost(async () => report, undefined, render).then(() => { done = true; });
        const host = hostTab({ autoReceive: false });
        host.ready();
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "report", html: "<p>Cuti</p>" }]);
        expect(done).toBe(false);
        host.channel.postMessage({ type: "received" });
        await result;
        expect(done).toBe(true);
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(true);
    });

    it("rejects when the host expired before the app tab handled its ready", async () => {
        const result = printTableReportInHost(async () => report, undefined, render);
        const settled = result.catch((error: unknown) => error);
        const host = hostTab({ autoReceive: false });
        host.ready();
        host.channel.postMessage({ type: "expired" });
        expect(await settled).toMatchObject({ message: "Waktu menyiapkan laporan habis. Persempit filter atau coba lagi." });
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(true);
    });

    it("rejects when the host expires after the report was sent", async () => {
        const result = printTableReportInHost(async () => report, undefined, render);
        const settled = result.catch((error: unknown) => error);
        const host = hostTab({ autoReceive: false });
        host.ready();
        await vi.advanceTimersByTimeAsync(0);
        host.channel.postMessage({ type: "expired" });
        expect(await settled).toMatchObject({ message: "Waktu menyiapkan laporan habis. Persempit filter atau coba lagi." });
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "report", html: "<p>Cuti</p>" }]);
    });

    it("sends fail and rejects when no receipt arrives within 10 s", async () => {
        const result = printTableReportInHost(async () => report, undefined, render);
        const settled = result.catch((error: unknown) => error);
        const host = hostTab({ autoReceive: false });
        host.ready();
        await vi.advanceTimersByTimeAsync(10_000);
        expect(await settled).toMatchObject({ message: "Waktu menyiapkan laporan habis. Persempit filter atau coba lagi." });
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "report", html: "<p>Cuti</p>" }, { type: "fail" }]);
    });

    it("falls back to the current popup without BroadcastChannel", async () => {
        vi.stubGlobal("BroadcastChannel", undefined);
        const load = async () => report;
        const preparedBy = { fullName: "Budi Santoso", position: "Staf HR", division: "Human Resources" };
        mocks.printTableReport.mockResolvedValue(undefined);
        await printTableReportInHost(load, preparedBy, render);
        expect(mocks.printTableReport.mock.calls).toEqual([[load, preparedBy, render]]);
        expect(open).not.toHaveBeenCalled();
    });
});

describe("printHtmlInHost (wo-single-approval AC47)", () => {
    let open: ReturnType<typeof vi.spyOn>;
    beforeEach(() => {
        vi.useFakeTimers();
        FakeBroadcastChannel.reset();
        vi.stubGlobal("BroadcastChannel", FakeBroadcastChannel);
        vi.spyOn(crypto, "randomUUID").mockReturnValue(JOB);
        open = vi.spyOn(window, "open").mockReturnValue(null);
        visibility = "visible";
        vi.spyOn(document, "visibilityState", "get").mockImplementation(() => visibility);
        vi.spyOn(document, "hasFocus").mockReturnValue(true);
    });
    afterEach(() => {
        vi.useRealTimers();
        vi.unstubAllGlobals();
        vi.restoreAllMocks();
        mocks.printTableReport.mockReset();
    });

    it("opens the host tab with noopener, never a sized popup, and posts the loaded HTML", async () => {
        const result = printHtmlInHost(async () => "<p>Laporan</p>");
        expect(open.mock.calls).toEqual([[`/print-host.html#${JOB}`, "_blank", "noopener"]]);
        const host = hostTab();
        host.ready();
        await expect(result).resolves.toBeUndefined();
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "report", html: "<p>Laporan</p>" }]);
        expect(FakeBroadcastChannel.channels[0]?.closed).toBe(true);
    });

    it("sends fail and rejects when the loader fails", async () => {
        const failure = new Error("load failed");
        const result = printHtmlInHost(() => Promise.reject(failure));
        const settled = result.catch((error: unknown) => error);
        const host = hostTab();
        host.ready();
        expect(await settled).toBe(failure);
        await vi.advanceTimersByTimeAsync(0);
        expect(host.received).toEqual([{ type: "ack" }, { type: "fail" }]);
    });

    it("opens nothing and rejects with the unsupported message without BroadcastChannel, with no popup fallback", async () => {
        vi.stubGlobal("BroadcastChannel", undefined);
        await expect(printHtmlInHost(async () => "<p>Laporan</p>")).rejects.toMatchObject({ message: "Browser tidak mendukung cetak. Perbarui browser lalu coba lagi." });
        expect(open).not.toHaveBeenCalled();
        expect(mocks.printTableReport).not.toHaveBeenCalled();
    });
});
