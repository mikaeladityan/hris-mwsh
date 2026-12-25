/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { isRedirect } from "@tanstack/react-router";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Route as NameTidyRoute } from "@/app/(application)/system-settings/name-tidy/index";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseSettingsParameterDetailDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { errorAtom } from "@/shared/store";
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
vi.mock("@/features/settings/name-tidy/use.name-tidy", () => ({
    useNameTidySummary: () => hooks.summary,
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

import { NameTidyPage } from "@/features/settings/name-tidy/components/name-tidy-page";
import * as parameterService from "@/features/settings/parameter/parameter.service";
import { nameTidyQueries } from "@/features/settings/name-tidy/name-tidy.queries";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";

const createVersion = () => vi.mocked(parameterService.createVersion);

const KEY = "name_tidy.rules";
const DETAIL = { key: KEY, earliest_effective_from: "2026-12-30" } as ResponseSettingsParameterDetailDTO;
const RULES = { fixed_words: ["bin", "binti", "van", "de", "al"], short_capitals_max_letters: 3 };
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
                <NameTidyPage />
            </JotaiProvider>
        </QueryClientProvider>
    );
    const { rerender } = render(tree());
    return { store, qc, rerender: () => rerender(tree()) };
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
const fill = (label: RegExp, value: string) => fireEvent.change(textbox(label), { target: { value } });
const save = () => fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
const summaryOf = (over: Record<string, unknown> = {}) => ({
    data: { current: RULES, currentInvalid: false, next: { kind: "none" }, ...over },
    isLoading: false,
    isError: false,
    refetch: vi.fn(),
});

beforeEach(() => {
    hooks.summary = summaryOf();
    hooks.detail = { data: DETAIL, isLoading: false, isError: false, refetch: vi.fn() };
    createVersion().mockReset();
});
afterEach(() => vi.clearAllMocks());

describe("Name tidy page: summary (AC169, AC175)", () => {
    it("shows the title, the five words, the limit, and the link to the version history", () => {
        renderPage([READ]);

        expect(screen.getByRole("heading", { name: "Aturan Perapian Nama" })).toBeTruthy();
        expect(screen.getByText("5 kata pengecualian (bin, binti, van, de, al)")).toBeTruthy();
        expect(screen.getByText("Huruf kapital pendek: 3")).toBeTruthy();
        const link = screen.getByRole("link", { name: "Lihat Riwayat Versi" });
        expect(link.getAttribute("href")).toBe("/system-settings/parameters/name_tidy.rules");
    });

    it("shows the date of the next version", () => {
        hooks.summary = summaryOf({ next: { kind: "date", effective_from: "2026-12-30" } });
        renderPage([READ]);

        expect(screen.getByText(`Versi berikutnya mulai ${formatCalendarDate(new Date("2026-12-30"))}`)).toBeTruthy();
    });

    it("says there is no scheduled version and says when the date is unknown", () => {
        const { rerender } = renderPage([READ]);
        expect(screen.getByText("Tidak ada versi terjadwal")).toBeTruthy();

        hooks.summary = summaryOf({ next: { kind: "unknown" } });
        rerender();
        expect(screen.getByText("Tanggal tidak dapat ditentukan")).toBeTruthy();
    });

    it("shows the empty state when no version exists (BR79)", () => {
        hooks.summary = summaryOf({ current: null });
        renderPage([READ]);

        expect(screen.getByText("Aturan belum diatur. Menyimpan nama gagal sampai aturan diisi.")).toBeTruthy();
    });

    it("shows a skeleton while loading", () => {
        hooks.summary = { ...hooks.summary, data: undefined, isLoading: true };
        renderPage([READ]);

        expect(document.querySelector('[data-slot="skeleton"]')).not.toBeNull();
        expect(screen.queryByText("Aturan perapian nama gagal dimuat.")).toBeNull();
    });

    it("shows an error with a retry action", () => {
        hooks.summary = { ...hooks.summary, data: undefined, isError: true };
        renderPage([READ]);

        expect(screen.getByText("Aturan perapian nama gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getAllByRole("button", { name: "Coba Lagi" })[0] as HTMLElement);
        expect(hooks.summary.refetch).toHaveBeenCalled();
    });

    it("shows the form error state when the catalog entry fails to load", () => {
        hooks.detail = { data: undefined, isLoading: false, isError: true, refetch: vi.fn() };
        renderPage(GROUP_MAKER);

        expect(screen.getByText("Form gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(hooks.detail.refetch).toHaveBeenCalled();
    });
});

describe("Name tidy page: who sees the form (AC169)", () => {
    it("shows the form and Simpan only with settings:manage and company:access:all", () => {
        renderPage(GROUP_MAKER);

        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
        expect(textbox(/Kata pengecualian/).value).toBe("bin\nbinti\nvan\nde\nal");
    });

    it.each([
        ["a viewer", [READ]],
        ["a maker without company:access:all", [READ, PERMISSIONS.settings.manage]],
        ["an account with company:access:all but no settings:manage", [READ, PERMISSIONS.company.accessAll]],
    ])("shows read-only text and no Simpan to %s", (_, permissions) => {
        renderPage(permissions);

        expect(screen.queryByRole("button", { name: "Simpan" })).toBeNull();
        expect(screen.queryByRole("textbox")).toBeNull();
        expect(screen.getByText(/Kata yang selalu ditulis persis seperti di daftar ini/)).toBeTruthy();
        expect(screen.getAllByText("binti").length).toBeGreaterThan(0);
    });
});

describe("Name tidy page: field errors before the call (AC176)", () => {
    it.each([
        ["a space inside a line", "ok\ndua kata", "Baris 2: tulis satu kata tanpa spasi."],
        ["a no-break space", "dua\u00A0kata", "Baris 1: tulis satu kata tanpa spasi."],
        ["a word of 31 letters", "a".repeat(31), "Baris 1: kata terlalu panjang (maksimal 30 huruf)."],
        ["a duplicate on the match key", "İ\ni", "Baris 2: kata ini sudah ada di baris 1."],
        ["201 words", Array.from({ length: 201 }, (_, i) => `w${i}`).join("\n"), "Daftar terlalu panjang (maksimal 200 kata)."],
    ])("refuses %s and sends nothing", async (_, words, message) => {
        renderPage(GROUP_MAKER);

        fill(/Kata pengecualian/, words);
        fill(/Alasan/, "Uji aturan");
        save();

        expect(await screen.findByText(message)).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });

    it.each(["11", "-1", "", "abc"])("refuses the number %j", async (text) => {
        renderPage(GROUP_MAKER);

        fill(/Batas huruf kapital pendek/, text);
        fill(/Alasan/, "Uji angka");
        save();

        expect(await screen.findByText("Isi angka 0 sampai 10.")).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });

    // ntfe-r2 s0-F1: the shared TextareaForm wrapper owns the label, the error text, and the a11y attributes.
    it("labels the word list and shows its error through the wrapper, with no character counter and no maxlength", async () => {
        renderPage(GROUP_MAKER);
        const field = textbox(/Kata pengecualian/);

        expect(document.querySelector('label[for="fixed_words"]')?.textContent).toContain("Kata pengecualian");
        expect(field.id).toBe("fixed_words");
        expect(field.hasAttribute("maxlength")).toBe(false);
        // ntfe-r3 s0-F1: scope the no-counter check to the wrapper of this field; another field may show a counter.
        const fieldGroup = within(field.closest("div.space-y-1\\.5") as HTMLElement);
        expect(fieldGroup.queryByText(/^\d+\/\d+$/)).toBeNull();

        fill(/Kata pengecualian/, "ok\ndua kata");
        fill(/Alasan/, "Uji label");
        save();

        const error = await screen.findByText("Baris 2: tulis satu kata tanpa spasi.");
        expect(error.id).toBe("fixed_words-error");
        expect(field.getAttribute("aria-invalid")).toBe("true");
        const described = (field.getAttribute("aria-describedby") ?? "").split(" ");
        expect(described).toEqual(expect.arrayContaining(["fixed-words-help", "fixed-words-count", "fixed_words-error"]));
    });

    it("refuses a blank reason", async () => {
        renderPage(GROUP_MAKER);

        save();

        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });
});

describe("Name tidy page: save (AC169)", () => {
    it("sends a global version with the trimmed words and an idempotency key", async () => {
        createVersion().mockResolvedValueOnce({ id: "v1" } as never);
        renderPage(GROUP_MAKER);

        fill(/Kata pengecualian/, "  bin \n\nMcDonald\nSE");
        fill(/Batas huruf kapital pendek/, "2");
        fill(/Alasan/, "Tambah kata");
        save();

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(1));
        expect(createVersion().mock.calls[0]).toEqual([
            KEY,
            {
                scope_level: "global",
                scope_id: null,
                value: { fixed_words: ["bin", "McDonald", "SE"], short_capitals_max_letters: 2 },
                effective_from: "2026-12-30",
                reason: "Tambah kata",
                idempotency_key: expect.stringMatching(/^[0-9a-f-]{36}$/),
            },
        ]);
    });

    it("starts an empty form with the first-value limit when no version exists", () => {
        hooks.summary = summaryOf({ current: null });
        renderPage(GROUP_MAKER);

        expect(textbox(/Kata pengecualian/).value).toBe("");
        expect(textbox(/Batas huruf kapital pendek/).value).toBe("3");
    });
});

describe("Name tidy page: server answers (AC176)", () => {
    it("maps a 422 on a word index to the typed line under the word list", async () => {
        createVersion().mockRejectedValueOnce(
            new ApiClientError(422, "Validasi gagal", { details: [{ path: ["value", "fixed_words", 1], message: "kata tidak boleh berisi spasi" }] }),
        );
        renderPage(GROUP_MAKER);

        fill(/Kata pengecualian/, "bin\n\nvan");
        fill(/Alasan/, "Uji server");
        save();

        const message = await screen.findByText("Baris 3: kata tidak boleh berisi spasi");
        expect(message.closest('[data-slot="alert"]')).toBeNull();
        expect(textbox(/Kata pengecualian/).getAttribute("aria-invalid")).toBe("true");
    });

    it("maps a 422 on reason to that field", async () => {
        createVersion().mockRejectedValueOnce(
            new ApiClientError(422, "Validasi gagal", { details: [{ path: ["reason"], message: "Alasan terlalu pendek" }] }),
        );
        renderPage(GROUP_MAKER);

        fill(/Alasan/, "x");
        save();

        const message = await screen.findByText("Alasan terlalu pendek");
        expect(message.closest('[data-slot="alert"]')).toBeNull();
        expect(textbox(/Alasan/).getAttribute("aria-invalid")).toBe("true");
    });

    it("shows a 422 on `value` without a field in the form Alert", async () => {
        createVersion().mockRejectedValueOnce(
            new ApiClientError(422, "Validasi gagal", { details: [{ path: ["value"], message: "Nilai tidak sesuai dengan aturan parameter ini" }] }),
        );
        renderPage(GROUP_MAKER);

        fill(/Alasan/, "Uji nilai");
        save();

        const message = await screen.findByText("Nilai tidak sesuai dengan aturan parameter ini");
        expect(message.closest('[data-slot="alert"]')).not.toBeNull();
    });

    it("shows the toast text for a 403", async () => {
        createVersion().mockRejectedValueOnce(new ApiClientError(403, "Forbidden", {}));
        const { store } = renderPage(GROUP_MAKER);

        fill(/Alasan/, "Uji akses");
        save();

        await waitFor(() =>
            expect(store.get(errorAtom)?.message).toBe("Anda tidak punya akses untuk mengubah aturan perapian nama."),
        );
    });

    it("shows a toast for a 409 and reads the rules again", async () => {
        createVersion().mockRejectedValueOnce(new ApiClientError(409, "Conflict", {}));
        const { store, qc } = renderPage(GROUP_MAKER);
        const invalidate = vi.spyOn(qc, "invalidateQueries");

        fill(/Alasan/, "Uji konflik");
        save();

        await waitFor(() => expect(store.get(errorAtom)?.message).toMatch(/Data berubah saat Anda menyimpan/));
        // ntfe-r1 s3-F1: the reload is a call on the parameter root, and the summary key sits under that root.
        expect(invalidate).toHaveBeenCalledWith({ queryKey: SETTINGS_KEYS.parameter, type: "all" });
        expect(nameTidyQueries.summary("u1").queryKey.slice(0, SETTINGS_KEYS.parameter.length)).toEqual([...SETTINGS_KEYS.parameter]);
    });

    // ntfe-r1 s0-F1: a raw `maxLength` counts UTF-16 units and would cut a valid list (200 words of 30 letters outside the BMP).
    it("takes 200 words of 30 letters outside the BMP: no maxlength attribute, the whole list reaches the payload", async () => {
        createVersion().mockResolvedValueOnce({ id: "v1" } as never);
        renderPage(GROUP_MAKER);
        const words = Array.from({ length: 200 }, (_, i) => String.fromCodePoint(0x20000 + i).repeat(30));

        expect(textbox(/Kata pengecualian/).hasAttribute("maxlength")).toBe(false);
        fill(/Kata pengecualian/, words.join("\n"));
        fill(/Alasan/, "Daftar penuh");
        save();

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(1));
        expect((createVersion().mock.calls[0]?.[1] as { value: { fixed_words: string[] } }).value.fixed_words).toEqual(words);
    });

    it("shows the uncertain state after a lost answer and resends with the same key (DS-M07)", async () => {
        createVersion()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockResolvedValueOnce({ id: "v1" } as never);
        renderPage(GROUP_MAKER);

        fill(/Alasan/, "Uji jaringan");
        save();

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(textbox(/Alasan/).closest("fieldset")?.disabled).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(2));
        expect(createVersion().mock.calls[1]).toEqual(createVersion().mock.calls[0]);
    });
});

// ntfe-r1 s0-F2: a failed re-read keeps the last data, so the form stays mounted and the draft stays.
describe("Name tidy page: a failed re-read keeps the draft", () => {
    it("keeps the typed words when the summary re-read fails, and shows the error with Coba Lagi", () => {
        const { rerender } = renderPage(GROUP_MAKER);
        fill(/Kata pengecualian/, "draf baru");

        hooks.summary = { ...hooks.summary, isError: true } as typeof hooks.summary;
        rerender();

        expect(textbox(/Kata pengecualian/).value).toBe("draf baru");
        expect(screen.getByText("Aturan perapian nama gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getAllByRole("button", { name: "Coba Lagi" })[0] as HTMLElement);
        expect(hooks.summary.refetch).toHaveBeenCalled();
        hooks.summary = summaryOf();
        rerender();
        expect(textbox(/Kata pengecualian/).value).toBe("draf baru");
    });

    it("keeps the typed words when the catalog entry re-read fails", () => {
        const { rerender } = renderPage(GROUP_MAKER);
        fill(/Kata pengecualian/, "draf detail");

        hooks.detail = { ...hooks.detail, isError: true } as typeof hooks.detail;
        rerender();

        expect(textbox(/Kata pengecualian/).value).toBe("draf detail");
        expect(screen.getByText("Data terbaru gagal dimuat. Form tetap menampilkan data terakhir.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(hooks.detail.refetch).toHaveBeenCalled();
    });
});

describe("Name tidy page: Setel Ulang (DS-O05)", () => {
    it("asks before it drops changes and then restores the current value", async () => {
        renderPage(GROUP_MAKER);

        fill(/Kata pengecualian/, "baru");
        fireEvent.click(screen.getByRole("button", { name: "Setel Ulang" }));

        expect(await screen.findByText("Buang perubahan?")).toBeTruthy();
        expect(textbox(/Kata pengecualian/).value).toBe("baru");
        fireEvent.click(screen.getByRole("button", { name: "Buang" }));

        await waitFor(() => expect(textbox(/Kata pengecualian/).value).toBe("bin\nbinti\nvan\nde\nal"));
    });

    it("resets at once when nothing changed", () => {
        renderPage(GROUP_MAKER);

        fireEvent.click(screen.getByRole("button", { name: "Setel Ulang" }));

        expect(screen.queryByText("Buang perubahan?")).toBeNull();
    });
});

describe("/system-settings/name-tidy route guard (AC169)", () => {
    type BeforeLoad = (args: never) => unknown;
    const redirectOf = (permissions: string[]): string | undefined => {
        const store = createStore();
        store.set(currentUserAtom, user(permissions));
        try {
            (NameTidyRoute.options.beforeLoad as BeforeLoad)({ context: { store }, params: {} } as never);
        } catch (error) {
            if (isRedirect(error)) return error.options.to as string;
            throw error;
        }
        return undefined;
    };

    it("lets a session with settings:read in", () => {
        expect(redirectOf([READ])).toBeUndefined();
    });

    it.each([
        ["a session without settings:read", [PERMISSIONS.user.read]],
        ["settings:manage without settings:read", [PERMISSIONS.settings.manage]],
    ])("refuses %s", (_, permissions) => {
        expect(redirectOf(permissions)).toBe("/");
    });
});
