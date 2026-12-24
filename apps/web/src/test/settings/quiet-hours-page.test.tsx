/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseSettingsParameterDetailDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { errorAtom } from "@/shared/store";
import { PERMISSIONS } from "@/shared/permissions";

const hooks = vi.hoisted(() => ({
    summary: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    impact: { data: undefined as unknown, isLoading: false, isError: false },
    impactDate: vi.fn(),
    // When set, the impact answer depends on the date (AC96).
    impactFor: undefined as undefined | ((date: string | null) => unknown),
    detail: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ children, to }: { children: React.ReactNode; to: string }) => <a href={to}>{children}</a>,
}));
vi.mock("@/features/settings/quiet-hours/use.quiet-hours", () => ({
    useQuietHoursSummary: () => hooks.summary,
    useQuietHoursImpact: (date: string | null) => {
        hooks.impactDate(date);
        return hooks.impactFor ? hooks.impactFor(date) : hooks.impact;
    },
}));
// The write hook is the real one, on a faked service (FS12).
vi.mock("@/features/settings/parameter/use.parameter", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/parameter/use.parameter")>()),
    useParameterDetail: () => hooks.detail,
}));
vi.mock("@/features/settings/parameter/parameter.service", () => ({
    createVersion: vi.fn(),
    updateVersion: vi.fn(),
    cancelVersion: vi.fn(),
}));

import { QuietHoursPage } from "@/features/settings/quiet-hours/components/quiet-hours-page";
import * as parameterService from "@/features/settings/parameter/parameter.service";

const createVersion = () => vi.mocked(parameterService.createVersion);

const DETAIL = { key: "notification.quiet_hours", earliest_effective_from: "2026-12-30" } as ResponseSettingsParameterDetailDTO;
const WINDOW = { enabled: true, start: "22:00", end: "06:00", time_zone: "Asia/Jakarta" };
const READ = PERMISSIONS.settings.read;
const GROUP_MAKER = [READ, PERMISSIONS.settings.manage, PERMISSIONS.company.accessAll];

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});

function renderPage(permissions: string[]) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const tree = () => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <QuietHoursPage />
            </JotaiProvider>
        </QueryClientProvider>
    );
    const { rerender } = render(tree());
    // The hooks are mocked objects: a rerender reads their new state without a remount of the page.
    return { store, rerender: () => rerender(tree()) };
}

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;
Element.prototype.hasPointerCapture = () => false;
Element.prototype.releasePointerCapture = () => undefined;

// `hidden: true` keeps the field findable while a Radix dialog marks the page behind it aria-hidden.
const textbox = (label: RegExp) => screen.getByRole("textbox", { name: label, hidden: true }) as HTMLInputElement;
const fill = (label: RegExp, value: string) => fireEvent.change(textbox(label), { target: { value } });
const timeInput = (label: string) => screen.getByLabelText(new RegExp(`^${label}`)) as HTMLInputElement;
const setTime = (label: string, value: string) => fireEvent.change(timeInput(label), { target: { value } });

/** Opens the zone combobox, types a name, and picks "Buat baru". */
function typeZone(name: string) {
    fireEvent.click(screen.getByRole("combobox", { name: /Zona Waktu/ }));
    fireEvent.change(screen.getByPlaceholderText("Cari atau buat baru..."), { target: { value: name } });
}
/** Opens the real calendar of "Berlaku Mulai" and picks a day of the month that it shows (December 2026). */
function pickDay(day: string) {
    fireEvent.click(screen.getByRole("button", { name: "Berlaku Mulai" }));
    const cell = screen.getAllByRole("gridcell").map((c) => c.querySelector("button")).find((b) => b?.textContent === day);
    fireEvent.click(cell as HTMLElement);
}
function pickNewZone(name: string) {
    typeZone(name);
    fireEvent.click(screen.getByRole("option", { name: `Buat baru: ${name}` }));
}

beforeEach(() => {
    hooks.summary = { data: { current: WINDOW, next: null }, isLoading: false, isError: false, refetch: vi.fn() };
    hooks.impact = { data: { affected_versions: [] }, isLoading: false, isError: false };
    hooks.impactDate.mockReset();
    hooks.impactFor = undefined;
    hooks.detail = { data: DETAIL, isLoading: false, isError: false, refetch: vi.fn() };
    createVersion().mockReset();
});
afterEach(() => vi.clearAllMocks());

describe("Quiet hours page: summary (AC84, AC94)", () => {
    it("shows an active window with times and zone", () => {
        renderPage([READ]);

        expect(screen.getByRole("heading", { name: "Jam Tenang Notifikasi" })).toBeTruthy();
        expect(screen.getByText("Aktif, 22.00 sampai 06.00 (Asia/Jakarta)")).toBeTruthy();
    });

    it("shows Tidak aktif for a disabled value", () => {
        hooks.summary = { ...hooks.summary, data: { current: { ...WINDOW, enabled: false }, next: null } };
        renderPage([READ]);

        expect(screen.getByText("Tidak aktif")).toBeTruthy();
    });

    it("shows Belum diatur and the sentence that push has no quiet hours", () => {
        hooks.summary = { ...hooks.summary, data: { current: null, next: null } };
        renderPage([READ]);

        expect(screen.getByText("Belum diatur")).toBeTruthy();
        expect(screen.getByText("Push dikirim tanpa jam tenang.")).toBeTruthy();
    });

    it("shows the line of the next version with its date", () => {
        hooks.summary = { ...hooks.summary, data: { current: WINDOW, next: { effective_from: "2026-12-28", value: { ...WINDOW, enabled: false } } } };
        renderPage([READ]);

        const date = formatCalendarDate(new Date("2026-12-28"));
        expect(screen.getByText(`Versi berikutnya mulai ${date}: Tidak aktif`)).toBeTruthy();
    });

    it("shows the fixed explanation in an Alert", () => {
        renderPage([READ]);

        expect(screen.getByText(/Push yang jatuh pada jam tenang ditunda sampai jam tenang selesai/)).toBeTruthy();
        expect(screen.getByText(/berakhir tepat pada atau setelah batas waktu pengiriman, push tidak dikirim/)).toBeTruthy(); // AC79
        expect(screen.getByText(/Notifikasi di lonceng tetap masuk\./)).toBeTruthy();
    });

    it("shows a skeleton while loading", () => {
        hooks.summary = { ...hooks.summary, data: undefined, isLoading: true };
        renderPage([READ]);

        expect(document.querySelector('[data-slot="skeleton"]')).not.toBeNull();
        expect(screen.queryByText("Nilai jam tenang gagal dimuat.")).toBeNull();
    });

    it("shows a retry action on error", () => {
        hooks.summary = { ...hooks.summary, data: undefined, isError: true };
        renderPage([READ]);

        expect(screen.getByText("Nilai jam tenang gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getAllByRole("button", { name: "Coba Lagi" })[0] as HTMLElement);
        expect(hooks.summary.refetch).toHaveBeenCalled();
    });

    // AC84: the worker ignores a stored value that breaks the rules, so the page must not say "Aktif".
    it("says that quiet hours do not apply when the stored value breaks the rules", () => {
        hooks.summary = { ...hooks.summary, data: { current: null, currentInvalid: true, next: null } };
        renderPage([READ]);

        expect(screen.getByText("Nilai tersimpan tidak valid. Jam tenang tidak berlaku.")).toBeTruthy();
        expect(screen.queryByText("Belum diatur")).toBeNull();
        expect(screen.getByText("Push dikirim tanpa jam tenang.")).toBeTruthy();
    });
});

describe("Quiet hours page: who sees the form (AC93)", () => {
    it("shows the form and Simpan only with settings:manage and company:access:all", () => {
        renderPage(GROUP_MAKER);

        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
        expect(screen.getByRole("switch", { name: "Aktif" })).toBeTruthy();
    });

    it.each([
        ["a viewer", [READ]],
        ["a maker without company:access:all", [READ, PERMISSIONS.settings.manage]],
        // The scope permission alone is not enough: settings:manage is the check under test.
        ["an account with company:access:all but no settings:manage", [READ, PERMISSIONS.company.accessAll]],
    ])("shows the read-only value and no Simpan to %s", (_, permissions) => {
        renderPage(permissions);

        expect(screen.queryByRole("button", { name: "Simpan" })).toBeNull();
        expect(screen.queryByRole("switch")).toBeNull();
        expect(screen.getByText("Asia/Jakarta")).toBeTruthy();
        expect(screen.getByText("22.00")).toBeTruthy();
    });
});

describe("Quiet hours page: field errors before the call (AC88, AC95)", () => {
    it("refuses equal start and end times and sends nothing", async () => {
        renderPage(GROUP_MAKER);

        setTime("Selesai", "22:00");
        fill(/Alasan/, "Uji jam sama");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Jam selesai harus berbeda dari jam mulai")).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });

    it("refuses an empty time and sends nothing", async () => {
        renderPage(GROUP_MAKER);

        setTime("Mulai", "");
        fill(/Alasan/, "Uji jam kosong");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Jam harus berformat JJ:MM, 00:00 sampai 23:59")).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });

    it("refuses a blank reason", async () => {
        renderPage(GROUP_MAKER);

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });

    it("does not let the maker pick the name Local", () => {
        renderPage(GROUP_MAKER);

        typeZone("Local");

        expect(screen.queryByRole("option", { name: /^Buat baru/ })).toBeNull();
        expect(screen.getByText("Nama zona waktu tidak valid.")).toBeTruthy();
    });

    it("does not let the maker pick a name that breaks the pattern", () => {
        renderPage(GROUP_MAKER);

        typeZone("Mars Base!");

        expect(screen.queryByRole("option", { name: /^Buat baru/ })).toBeNull();
    });
});

describe("Quiet hours page: zone suggestions (AC95)", () => {
    it("suggests the Indonesian zones first and the area-less names at the end", () => {
        renderPage(GROUP_MAKER);

        fireEvent.click(screen.getByRole("combobox", { name: /Zona Waktu/ }));
        const names = screen.getAllByRole("option").map((option) => option.textContent ?? "");

        expect(names.slice(0, 4)).toEqual(["Asia/Jakarta (WIB)", "Asia/Pontianak (WIB)", "Asia/Makassar (WITA)", "Asia/Jayapura (WIT)"]);
        expect(names.slice(-5)).toEqual(["UTC", "EST5EDT", "CST6CDT", "MST7MDT", "PST8PDT"]);
    });

    it("sends a typed name that is not in the suggestions, such as GMT", async () => {
        createVersion().mockResolvedValueOnce({ id: "v1" } as never);
        renderPage(GROUP_MAKER);

        pickNewZone("GMT");
        fill(/Alasan/, "Pakai GMT");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(1));
        expect(createVersion().mock.calls[0]).toEqual([
            "notification.quiet_hours",
            expect.objectContaining({
                scope_level: "global",
                scope_id: null,
                value: { enabled: true, start: "22:00", end: "06:00", time_zone: "GMT" },
                effective_from: "2026-12-30",
                reason: "Pakai GMT",
                idempotency_key: expect.stringMatching(/^[0-9a-f-]{36}$/),
            }),
        ]);
    });
});

describe("Quiet hours page: server answers (AC88, BR60)", () => {
    it("shows a 422 on `value` in the form-level Alert and under no field", async () => {
        createVersion().mockRejectedValueOnce(
            new ApiClientError(422, "Validasi gagal", {
                details: [{ code: "invalid_value", path: ["value"], message: "Nilai tidak sesuai dengan aturan parameter ini" }],
            }),
        );
        renderPage(GROUP_MAKER);

        pickNewZone("Mars/Base");
        fill(/Alasan/, "Uji zona");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        const message = await screen.findByText("Nilai tidak sesuai dengan aturan parameter ini");
        expect(message.closest('[data-slot="alert"]')).not.toBeNull();
        expect((createVersion().mock.calls[0]?.[1] as { value: { time_zone: string } }).value.time_zone).toBe("Mars/Base");
        const zoneField = screen.getByRole("combobox", { name: /Zona Waktu/ });
        expect(zoneField.getAttribute("aria-invalid")).toBeNull();
        expect(zoneField.parentElement?.querySelector("p.text-destructive")).toBeNull();
    });

    it("maps a 422 on reason to that field", async () => {
        createVersion().mockRejectedValueOnce(
            new ApiClientError(422, "Validasi gagal", { details: [{ code: "invalid_value", path: ["reason"], message: "Alasan terlalu pendek" }] }),
        );
        renderPage(GROUP_MAKER);

        fill(/Alasan/, "x");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        // The message is not in the form Alert. The field is invalid and refers to the message by its id.
        const message = await screen.findByText("Alasan terlalu pendek");
        expect(message.closest('[data-slot="alert"]')).toBeNull();
        const field = textbox(/Alasan/);
        expect(field.getAttribute("aria-invalid")).toBe("true");
        expect(message.id).not.toBe("");
        expect(field.getAttribute("aria-describedby")).toBe(message.id);
    });

    it("shows the toast text for a 403", async () => {
        createVersion().mockRejectedValueOnce(new ApiClientError(403, "Forbidden", {}));
        const { store } = renderPage(GROUP_MAKER);

        fill(/Alasan/, "Uji akses");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(store.get(errorAtom)?.message).toBe("Anda tidak punya akses untuk mengubah jam tenang."));
    });

    it("shows the uncertain state after a lost answer and resends with the same key (DS-M07)", async () => {
        createVersion()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockResolvedValueOnce({ id: "v1" } as never);
        renderPage(GROUP_MAKER);

        fill(/Alasan/, "Uji jaringan");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(2));
        expect(createVersion().mock.calls[1]).toEqual(createVersion().mock.calls[0]);
    });

    // FS12: the attempt slot is in the page. A failed detail read replaces the form, and the remount keeps the attempt.
    it("keeps the attempt and its key when the detail read fails and recovers", async () => {
        createVersion()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockResolvedValueOnce({ id: "v1" } as never);
        const { rerender } = renderPage(GROUP_MAKER);
        setTime("Selesai", "05:30");
        pickDay("31");
        fill(/Alasan/, "Uji pemuatan ulang");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();

        hooks.detail = { data: undefined, isLoading: false, isError: true, refetch: vi.fn() };
        rerender();
        expect(screen.getByText("Form gagal dimuat.")).toBeTruthy();
        hooks.detail = { data: DETAIL, isLoading: false, isError: false, refetch: vi.fn() };
        rerender();

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        // The locked form shows exactly what "Kirim Ulang" sends: the time, the date, and the reason of the attempt.
        expect(textbox(/Alasan/).value).toBe("Uji pemuatan ulang");
        expect(timeInput("Selesai").value).toBe("05:30");
        expect(screen.getByRole("button", { name: "Berlaku Mulai" }).textContent).toContain("31");
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(2));
        expect(createVersion().mock.calls[1]).toEqual(createVersion().mock.calls[0]);
    });

    it("locks the fields and Setel Ulang while the answer is uncertain", async () => {
        createVersion().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        renderPage(GROUP_MAKER);
        fill(/Alasan/, "Uji kunci");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await screen.findByText("Status penyimpanan belum pasti");

        expect(textbox(/Alasan/).closest("fieldset")?.disabled).toBe(true);
        expect((screen.getByRole("button", { name: "Setel Ulang" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("locks the fields while the first save is pending and unlocks them after a refusal", async () => {
        let refuse: (error: unknown) => void = () => undefined;
        createVersion().mockReturnValueOnce(new Promise((_, reject) => (refuse = reject)));
        renderPage(GROUP_MAKER);
        fill(/Alasan/, "Uji menunggu");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(textbox(/Alasan/).closest("fieldset")?.disabled).toBe(true));
        expect((screen.getByRole("button", { name: "Setel Ulang" }) as HTMLButtonElement).disabled).toBe(true);

        refuse(new ApiClientError(422, "Validasi gagal", { details: [{ code: "invalid_value", path: ["reason"], message: "Alasan ditolak" }] }));

        await screen.findByText("Alasan ditolak");
        await waitFor(() => expect(textbox(/Alasan/).closest("fieldset")?.disabled).toBe(false));
    });

    it("resets the form from the sent payload after a resend succeeds", async () => {
        createVersion()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockResolvedValueOnce({ id: "v1" } as never);
        renderPage(GROUP_MAKER);
        setTime("Selesai", "05:30");
        fill(/Alasan/, "Uji kirim ulang");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await screen.findByText("Status penyimpanan belum pasti");

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(textbox(/Alasan/).value).toBe(""));
        expect(timeInput("Selesai").value).toBe("05:30");
        expect(screen.queryByText("Status penyimpanan belum pasti")).toBeNull();
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
    });
});

describe("Quiet hours page: Dampak (AC96)", () => {
    it("asks the impact for the start date and keeps Simpan enabled", () => {
        renderPage(GROUP_MAKER);

        expect(hooks.impactDate).toHaveBeenLastCalledWith("2026-12-30");
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(false);
    });

    it("shows the impact of the new date and drops the impact of the old date after the maker changes the start date", () => {
        const ended = (effective_to: string) => ({
            data: { affected_versions: [{ version_id: "v-old", effective_from: "2026-12-01", effective_to, value: WINDOW, change: "ended" }] },
            isLoading: false,
            isError: false,
        });
        // The old date ends the version on 2027-01-10. The new date ends it on 2027-01-11.
        hooks.impactFor = (date) => (date === "2026-12-31" ? ended("2027-01-11") : ended("2027-01-10"));
        renderPage(GROUP_MAKER);
        // The first request holds the start date of the form, not null and not another date.
        expect(hooks.impactDate).toHaveBeenCalledWith("2026-12-30");
        expect(hooks.impactDate).not.toHaveBeenCalledWith("2026-12-31");
        expect(screen.getByText(formatCalendarDate(new Date("2027-01-10")))).toBeTruthy();

        pickDay("31");

        expect(hooks.impactDate).toHaveBeenLastCalledWith("2026-12-31");
        expect(screen.getByText(formatCalendarDate(new Date("2027-01-11")))).toBeTruthy();
        expect(screen.queryByText(formatCalendarDate(new Date("2027-01-10")))).toBeNull();
    });

    it("shows Diakhiri with the end date of the version that the change ends", () => {
        hooks.impact = {
            data: {
                affected_versions: [
                    { version_id: "v-old", effective_from: "2026-12-01", effective_to: "2026-12-28", value: WINDOW, change: "ended" },
                ],
            },
            isLoading: false,
            isError: false,
        };
        renderPage(GROUP_MAKER);

        expect(screen.getByText("Diakhiri")).toBeTruthy();
        expect(screen.getByText(formatCalendarDate(new Date("2026-12-28")))).toBeTruthy();
    });

    it("keeps Simpan enabled when the impact fails to load", () => {
        hooks.impact = { data: undefined, isLoading: false, isError: true };
        renderPage(GROUP_MAKER);

        expect(screen.getByText("Dampak gagal dimuat. Perubahan tetap bisa disimpan.")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(false);
    });
});

describe("Quiet hours page: Setel Ulang (DS-O05)", () => {
    it("asks before it drops changes and then restores the current value", async () => {
        renderPage(GROUP_MAKER);

        fill(/Alasan/, "Belum selesai");
        fireEvent.click(screen.getByRole("button", { name: "Setel Ulang" }));

        expect(await screen.findByText("Buang perubahan?")).toBeTruthy();
        expect(textbox(/Alasan/).value).toBe("Belum selesai");
        fireEvent.click(screen.getByRole("button", { name: "Buang" }));

        await waitFor(() => expect(textbox(/Alasan/).value).toBe(""));
    });

    it("resets at once when nothing changed", () => {
        renderPage(GROUP_MAKER);

        fireEvent.click(screen.getByRole("button", { name: "Setel Ulang" }));

        expect(screen.queryByText("Buang perubahan?")).toBeNull();
    });
});
