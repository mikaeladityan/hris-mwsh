/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseSettingsTemplateDetailDTO, ResponseSettingsTemplateVersionListDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

type ResponseSettingsTemplateVersionDTO = ResponseSettingsTemplateVersionListDTO["items"][number];

type Feed = {
    data: unknown; isLoading: boolean; isError: boolean; isFetching: boolean;
    hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage: () => void; refetch: () => void;
};
const feed = (data?: unknown): Feed => ({
    data, isLoading: false, isError: false, isFetching: false,
    hasNextPage: false, isFetchingNextPage: false, fetchNextPage: vi.fn(), refetch: vi.fn(),
});

const hooks = vi.hoisted(() => ({
    detail: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    versions: undefined as unknown as Feed,
    navigate: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => hooks.navigate,
    Link: ({ children, to, params: _params, ...rest }: { children: React.ReactNode; to: string; params?: unknown }) => (
        <a href={to} {...rest}>
            {children}
        </a>
    ),
}));
// The reads are fakes; the write hook is the real one, on a faked service (FS12).
vi.mock("@/features/settings/template/use.template", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/template/use.template")>()),
    useTemplateDetail: () => hooks.detail,
    useTemplateVersions: () => hooks.versions,
}));
vi.mock("@/features/settings/template/template.service", () => ({ createVersion: vi.fn() }));

import { TemplateDetail } from "@/features/settings/template/components/template-detail";
import * as templateService from "@/features/settings/template/template.service";
import { notificationAtom } from "@/shared/store";

const createVersion = () => vi.mocked(templateService.createVersion);
const KEY = expect.stringMatching(/^[0-9a-f-]{36}$/);

const CHANGE_ID = "0e8f1c3a-7b2d-4c5e-9f10-2a3b4c5d6e7f";

const DETAIL: ResponseSettingsTemplateDetailDTO = {
    key: "settings.change_submitted",
    name: "Perubahan diajukan",
    kind: "notification",
    current_version: null,
    has_pending_change: false,
    allowed_placeholders: ["{maker_name}", "{target_name}"],
    earliest_effective_from: "2026-12-23",
};

const version = (patch: Partial<ResponseSettingsTemplateVersionDTO>): ResponseSettingsTemplateVersionDTO => ({
    id: "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
    template_key: DETAIL.key,
    title: "Perubahan baru",
    body: "{maker_name} mengajukan {target_name}.",
    effective_from: "2026-10-01",
    effective_to: null,
    status: "effective",
    created_by: { id: "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e", name: "Maker" },
    pending_change_id: null,
    ...patch,
});
const page = (items: ResponseSettingsTemplateVersionDTO[]) => ({ pages: [{ items, page: 1, take: 50, total: items.length }] });

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});
const READER = [PERMISSIONS.settings.read];
// A template is global (BR27): a new version needs `settings:manage` AND `company:access:all`.
const GROUP_MAKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.manage, PERMISSIONS.company.accessAll];
const MAKER = GROUP_MAKER;
const COMPANY_MAKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.manage];

const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });

function renderDetail(permissions: string[]) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <TemplateDetail templateKey={DETAIL.key} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store };
}

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const openPanel = () => fireEvent.click(screen.getByRole("button", { name: "+ Tambah Versi" }));
const fillPanel = () => {
    fireEvent.change(screen.getByRole("textbox", { name: /Judul/ }), { target: { value: "Judul baru" } });
    fireEvent.change(screen.getByRole("textbox", { name: /Isi/ }), { target: { value: "{salary} naik" } });
    fireEvent.change(screen.getByRole("textbox", { name: /Alasan/ }), { target: { value: "Uji placeholder" } });
};

beforeEach(() => {
    hooks.detail = { data: DETAIL, isLoading: false, isError: false, refetch: vi.fn() };
    hooks.versions = feed(page([version({})]));
    createVersion().mockReset();
    hooks.navigate.mockReset();
});
afterEach(() => vi.clearAllMocks());

describe("Template detail: versions", () => {
    it("lists the versions with their title and status", () => {
        renderDetail(READER);

        expect(screen.getByText("Perubahan baru")).toBeTruthy();
        expect(screen.getByText("Berlaku")).toBeTruthy();
    });

    it("shows the body of a version as plain text, never as HTML (AB10)", () => {
        hooks.versions = feed(page([version({ title: "<b>Judul</b>", body: "<script>alert(1)</script><img src=x onerror=alert(2)>" })]));
        renderDetail(READER);

        expect(screen.getByText("<script>alert(1)</script><img src=x onerror=alert(2)>")).toBeTruthy();
        expect(document.querySelector("script")).toBeNull();
        expect(document.querySelector("img")).toBeNull();
        expect(document.querySelector("b")).toBeNull();
    });

    it("shows + Tambah Versi only with settings:manage", () => {
        renderDetail(READER);

        expect(screen.queryByRole("button", { name: "+ Tambah Versi" })).toBeNull();
    });

    it("hides + Tambah Versi from a maker without company:access:all (BR27)", () => {
        renderDetail(COMPANY_MAKER);

        expect(screen.queryByRole("button", { name: "+ Tambah Versi" })).toBeNull();
    });

    it("hides the empty-state + Tambah Versi from a maker without company:access:all (BR27)", () => {
        hooks.versions = feed(page([]));
        renderDetail(COMPANY_MAKER);

        expect(screen.getByText("Belum ada versi")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "+ Tambah Versi" })).toBeNull();
    });

    it("shows + Tambah Versi to a group maker with both keys (BR27)", () => {
        renderDetail(GROUP_MAKER);

        expect(screen.getByRole("button", { name: "+ Tambah Versi" })).toBeTruthy();
    });

    it("shows the empty state with + Tambah Versi for a maker", () => {
        hooks.versions = feed(page([]));
        renderDetail(MAKER);

        expect(screen.getByText("Belum ada versi")).toBeTruthy();
        expect(screen.getAllByRole("button", { name: "+ Tambah Versi" }).length).toBeGreaterThan(0);
    });

    it("shows the error state with Coba Lagi", () => {
        hooks.versions = { ...feed(), isError: true };
        renderDetail(READER);

        expect(screen.getByText("Versi gagal dimuat.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    });
});

describe("Template version panel (AC30)", () => {
    it("lists the allowed placeholders as read-only help under Isi", () => {
        renderDetail(MAKER);
        openPanel();

        expect(screen.getByText("{maker_name}")).toBeTruthy();
        expect(screen.getByText("{target_name}")).toBeTruthy();
    });

    it("blocks a blank reason in the browser and sends nothing", async () => {
        renderDetail(MAKER);
        openPanel();

        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });

    it("sends the body as typed and opens the pending change", async () => {
        createVersion().mockResolvedValue({ id: CHANGE_ID } as never);
        renderDetail(MAKER);
        openPanel();

        fireEvent.change(screen.getByRole("textbox", { name: /Judul/ }), { target: { value: "Judul baru" } });
        fireEvent.change(screen.getByRole("textbox", { name: /Isi/ }), { target: { value: "{maker_name} mengajukan" } });
        fireEvent.change(screen.getByRole("textbox", { name: /Alasan/ }), { target: { value: "Ubah teks" } });
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(1));
        expect(createVersion().mock.calls[0]).toEqual([
            DETAIL.key,
            { title: "Judul baru", body: "{maker_name} mengajukan", effective_from: "2026-12-23", reason: "Ubah teks", idempotency_key: KEY },
        ]);
        await waitFor(() =>
            expect(hooks.navigate).toHaveBeenCalledWith({ to: "/system-settings/approvals/$changeId", params: { changeId: CHANGE_ID } }),
        );
    });

    it("offers Periksa Data after a lost answer; it reads the data and keeps the attempt (DS-M07)", async () => {
        createVersion().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        const { store } = renderDetail(MAKER);
        openPanel();

        fillPanel();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Periksa Data" }));
        await waitFor(() => expect(store.get(notificationAtom).title).toBe("Periksa Data"));
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });

    it("resends the same key and body with Kirim Ulang, and opens the change", async () => {
        createVersion()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockResolvedValueOnce({ id: CHANGE_ID } as never);
        renderDetail(MAKER);
        openPanel();
        fillPanel();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await screen.findByText("Status penyimpanan belum pasti");
        expect(screen.getByRole("textbox", { name: /Judul/ }).matches(":disabled")).toBe(true);

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() =>
            expect(hooks.navigate).toHaveBeenCalledWith({ to: "/system-settings/approvals/$changeId", params: { changeId: CHANGE_ID } }),
        );
        expect(createVersion()).toHaveBeenCalledTimes(2);
        expect(createVersion().mock.calls[1]).toEqual(createVersion().mock.calls[0]);
    });

    describe("closing while the outcome is uncertain (DS-M07, FS12)", () => {
        const loseTheAnswer = async () => {
            createVersion().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
            renderDetail(MAKER);
            openPanel();
            fillPanel();
            fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
            await screen.findByText("Status penyimpanan belum pasti");
        };

        it("asks the question for Escape and keeps the panel open", async () => {
            await loseTheAnswer();

            fireEvent.keyDown(screen.getByRole("dialog", { name: "Versi Baru" }), { key: "Escape" });

            expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
            // The panel stays mounted behind the question (hidden from the accessibility tree by the modal).
            expect(screen.getByRole("button", { name: "Kirim Ulang", hidden: true })).toBeTruthy();
        });

        it("asks the question for Batal, and shows the attempt again after the panel opens again", async () => {
            await loseTheAnswer();

            fireEvent.click(screen.getByRole("button", { name: "Batal" }));
            fireEvent.click(await screen.findByRole("button", { name: "Tutup" }));
            await waitFor(() => expect(screen.queryByRole("dialog", { name: "Versi Baru" })).toBeNull());
            openPanel();

            expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
            expect((screen.getByRole("textbox", { name: /Judul/ }) as HTMLInputElement).value).toBe("Judul baru");
            expect(createVersion()).toHaveBeenCalledTimes(1);
        });

        it("keeps the attempt when the question is cancelled", async () => {
            await loseTheAnswer();
            fireEvent.click(screen.getByRole("button", { name: "Batal" }));

            const question = await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" });
            fireEvent.click(within(question).getByRole("button", { name: "Batal" }));

            await waitFor(() => expect(screen.queryByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeNull());
            expect(screen.getByRole("dialog", { name: "Versi Baru" })).toBeTruthy();
            expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        });
    });

    it("maps a 422 on an unknown placeholder to the body field (AC30)", async () => {
        createVersion().mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { details: [{ path: "body", message: "Placeholder {salary} tidak diizinkan" }] }),
        );
        renderDetail(MAKER);
        openPanel();

        fillPanel();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText("Placeholder {salary} tidak diizinkan")).toBeTruthy();
        expect(hooks.navigate).not.toHaveBeenCalled();
    });
});
