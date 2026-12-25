/** @vitest-environment jsdom */
// One case per row of `docs/modules/employee/ui.md` → Name tidy-up page → Elements (T19).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import type { ResponseSettingsParameterDetailDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const hooks = vi.hoisted(() => ({
    summary: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    detail: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ children, to, params }: { children: React.ReactNode; to: string; params?: { key: string } }) => (
        <a href={params ? to.replace("$key", params.key) : to}>{children}</a>
    ),
}));
vi.mock("@/features/settings/name-tidy/use.name-tidy", () => ({ useNameTidySummary: () => hooks.summary }));
vi.mock("@/features/settings/parameter/use.parameter", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/parameter/use.parameter")>()),
    useParameterDetail: () => hooks.detail,
}));
vi.mock("@/features/settings/parameter/parameter.service", () => ({
    createVersion: vi.fn(),
    updateVersion: vi.fn(),
    cancelVersion: vi.fn(),
}));

import { NameTidyPage } from "@/features/settings/name-tidy/components/name-tidy-page";
import * as parameterService from "@/features/settings/parameter/parameter.service";

const KEY = "name_tidy.rules";
const READ = PERMISSIONS.settings.read;
const GROUP_MAKER = [READ, PERMISSIONS.settings.manage, PERMISSIONS.company.accessAll];
const RULES = { fixed_words: ["bin", "binti", "van", "de", "al"], short_capitals_max_letters: 3 };
const DETAIL = { key: KEY, earliest_effective_from: "2026-12-30" } as ResponseSettingsParameterDetailDTO;

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});

function renderPage(permissions: string[]) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <NameTidyPage />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;
Element.prototype.hasPointerCapture = () => false;
Element.prototype.releasePointerCapture = () => undefined;

const textbox = (label: RegExp) => screen.getByRole("textbox", { name: label, hidden: true }) as HTMLInputElement;
const summaryOf = (current: unknown, next: unknown = { kind: "none" }) => ({
    data: { current, currentInvalid: false, next },
    isLoading: false,
    isError: false,
    refetch: vi.fn(),
});

beforeEach(() => {
    hooks.summary = summaryOf(RULES);
    hooks.detail = { data: DETAIL, isLoading: false, isError: false, refetch: vi.fn() };
    vi.mocked(parameterService.createVersion).mockReset();
});
afterEach(() => vi.clearAllMocks());

describe("Name tidy-up page: Elements rows (ui.md)", () => {
    it("Summary 'Aturan Saat Ini': the first 10 words and 'dan n lainnya', and the limit", () => {
        hooks.summary = summaryOf({ fixed_words: Array.from({ length: 12 }, (_, i) => `k${i + 1}`), short_capitals_max_letters: 4 });
        renderPage([READ]);

        expect(screen.getByRole("heading", { name: "Aturan Saat Ini" })).toBeTruthy();
        expect(screen.getByText("12 kata pengecualian (k1, k2, k3, k4, k5, k6, k7, k8, k9, k10 dan 2 lainnya)")).toBeTruthy();
        expect(screen.getByText("Huruf kapital pendek: 4")).toBeTruthy();
    });

    it("Summary 'Aturan Saat Ini': 'Belum diatur' state when no version exists", () => {
        hooks.summary = summaryOf(null);
        renderPage([READ]);

        expect(screen.getByText(/Aturan belum diatur\./)).toBeTruthy();
        expect(screen.queryByText(/kata pengecualian \(/)).toBeNull();
    });

    // ntfe-r1 s2-F1: one case per outcome, with the date of the fixture.
    it("Summary 'Versi berikutnya': a scheduled version shows its own date", () => {
        hooks.summary = summaryOf(RULES, { kind: "date", effective_from: "2026-12-30" });
        renderPage([READ]);

        expect(screen.getByText("Versi berikutnya mulai 30/12/2026")).toBeTruthy();
        expect(screen.queryByText("Tidak ada versi terjadwal")).toBeNull();
        expect(screen.queryByText("Tanggal tidak dapat ditentukan")).toBeNull();
    });

    it("Summary 'Versi berikutnya': no scheduled version", () => {
        hooks.summary = summaryOf(RULES, { kind: "none" });
        renderPage([READ]);

        expect(screen.getByText("Tidak ada versi terjadwal")).toBeTruthy();
        expect(screen.queryByText(/^Versi berikutnya mulai /)).toBeNull();
    });

    it("Summary 'Versi berikutnya': the date cannot be determined", () => {
        hooks.summary = summaryOf(RULES, { kind: "unknown" });
        renderPage([READ]);

        expect(screen.getByText("Tanggal tidak dapat ditentukan")).toBeTruthy();
        expect(screen.queryByText(/^Versi berikutnya mulai /)).toBeNull();
    });

    it("Info Alert: the fixed text", () => {
        renderPage([READ]);

        const alert = screen.getByText(/^Nama dirapikan saat disimpan:/).closest('[data-slot="alert"]');
        expect(alert?.textContent).toBe(
            "Nama dirapikan saat disimpan: spasi berlebih dihapus dan huruf awal tiap kata menjadi kapital. Aturan ini berlaku untuk nama karyawan, nama panggilan, tempat lahir, nama akun, dan nama posisi. Nama yang sudah tersimpan berubah hanya saat nama itu disimpan lagi.",
        );
    });

    it("Kata pengecualian: the counter, the two help texts, and no phrase 'huruf awal kata tidak dihitung'", () => {
        renderPage(GROUP_MAKER);

        expect(screen.getByText("5 dari 200 kata")).toBeTruthy();
        expect(screen.getByText("Kata yang selalu ditulis persis seperti di daftar ini, misalnya bin, SE, atau McDonald.")).toBeTruthy();
        // ntfe-r1 s2-F2: the full second line of ui.md, with both examples, written here and not read from the component.
        expect(
            screen.getByText(
                "Kata bertitik dan kata kapital pendek (jika ada kata lain di luar daftar yang memakai huruf kecil) tetap ditulis seperti diketik, dan menang atas daftar ini. Contoh: Ahmad AL Faruq tetap AL meski daftar memuat al. bin AL menjadi bin al, dan a PT menjadi A Pt, karena kata di luar daftar harus punya huruf kecil yang tetap kecil setelah dirapikan.",
            ),
        ).toBeTruthy();
        expect(document.body.textContent).not.toContain("huruf awal kata tidak dihitung");
        fireEvent.change(textbox(/Kata pengecualian/), { target: { value: "a\nb" } });
        expect(screen.getByText("2 dari 200 kata")).toBeTruthy();
    });

    it("Batas huruf kapital pendek: the input, the value, and the help text", () => {
        renderPage(GROUP_MAKER);

        const input = textbox(/Batas huruf kapital pendek/);
        expect(input.value).toBe("3");
        expect(input.getAttribute("inputmode")).toBe("numeric");
        expect(
            screen.getByText(
                "Kata kapital sepanjang ini atau lebih pendek tetap kapital jika ada kata di luar daftar yang punya huruf kecil yang tetap kecil setelah dirapikan, misalnya Budi PT tetap Budi PT, tetapi a PT menjadi A Pt. Isi 0 untuk mematikan.",
            ),
        ).toBeTruthy();
    });

    it("Berlaku Mulai: the default and the lower bound come from earliest_effective_from", () => {
        renderPage(GROUP_MAKER);

        const trigger = screen.getByRole("button", { name: "Berlaku Mulai" });
        expect(trigger.textContent).toContain("30");
        fireEvent.click(trigger);
        // The grid starts with the last days of November (outside days), so take the last button of each day number.
        const day = (text: string) =>
            screen.getAllByRole("gridcell").map((cell) => cell.querySelector("button")).filter((button) => button?.textContent === text).at(-1);
        expect(day("29")?.disabled).toBe(true);
        expect(day("30")?.disabled).toBe(false);
    });

    it("Alasan: required, a blank reason is refused", async () => {
        renderPage(GROUP_MAKER);

        expect(screen.getByText("Alasan").textContent).toContain("*");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(parameterService.createVersion).not.toHaveBeenCalled();
    });

    it("Simpan: the one primary action sends the version", async () => {
        vi.mocked(parameterService.createVersion).mockResolvedValueOnce({ id: "v1" } as never);
        renderPage(GROUP_MAKER);

        fireEvent.change(textbox(/Alasan/), { target: { value: "Uji" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(parameterService.createVersion).toHaveBeenCalledTimes(1));
        expect(screen.getAllByRole("button", { name: "Simpan" })).toHaveLength(1);
    });

    it("Setel Ulang: a ghost button that returns the form to the current value", async () => {
        renderPage(GROUP_MAKER);

        fireEvent.change(textbox(/Batas huruf kapital pendek/), { target: { value: "5" } });
        fireEvent.click(screen.getByRole("button", { name: "Setel Ulang" }));
        fireEvent.click(await screen.findByRole("button", { name: "Buang" }));

        await waitFor(() => expect(textbox(/Batas huruf kapital pendek/).value).toBe("3"));
    });

    it("Link 'Lihat Riwayat Versi': goes to the parameter detail of name_tidy.rules", () => {
        renderPage([READ]);

        expect(screen.getByRole("link", { name: "Lihat Riwayat Versi" }).getAttribute("href")).toBe("/system-settings/parameters/name_tidy.rules");
    });

    it.each([
        ["Viewer", [READ], false],
        ["Maker (settings:manage only)", [READ, PERMISSIONS.settings.manage], false],
        // ntfe-r1 s2-F3: the scope key alone does not save.
        ["Account with company:access:all but no settings:manage", [READ, PERMISSIONS.company.accessAll], false],
        ["Group maker (settings:manage and company:access:all)", GROUP_MAKER, true],
    ])("Permission matrix: %s reads the summary; saving is allowed = %s", (_, permissions, canSave) => {
        renderPage(permissions);

        expect(screen.getByRole("heading", { name: "Aturan Saat Ini" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Simpan" }) !== null).toBe(canSave);
    });
});
