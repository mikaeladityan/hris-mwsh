/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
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
    create: { mutateAsync: vi.fn(), isPending: false },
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
vi.mock("@/features/settings/template/use.template", () => ({
    useTemplateDetail: () => hooks.detail,
    useTemplateVersions: () => hooks.versions,
    useFormTemplateVersion: () => ({ create: hooks.create, resetKey: vi.fn() }),
}));

import { TemplateDetail } from "@/features/settings/template/components/template-detail";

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
const MAKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.manage];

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
    hooks.create.mutateAsync.mockReset();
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
        expect(hooks.create.mutateAsync).not.toHaveBeenCalled();
    });

    it("sends the body as typed and opens the pending change", async () => {
        hooks.create.mutateAsync.mockResolvedValue({ id: CHANGE_ID });
        renderDetail(MAKER);
        openPanel();

        fireEvent.change(screen.getByRole("textbox", { name: /Judul/ }), { target: { value: "Judul baru" } });
        fireEvent.change(screen.getByRole("textbox", { name: /Isi/ }), { target: { value: "{maker_name} mengajukan" } });
        fireEvent.change(screen.getByRole("textbox", { name: /Alasan/ }), { target: { value: "Ubah teks" } });
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        await waitFor(() => expect(hooks.create.mutateAsync).toHaveBeenCalledTimes(1));
        expect(hooks.create.mutateAsync.mock.calls[0]).toEqual([
            {
                key: DETAIL.key,
                body: { title: "Judul baru", body: "{maker_name} mengajukan", effective_from: "2026-12-23", reason: "Ubah teks" },
            },
        ]);
        await waitFor(() =>
            expect(hooks.navigate).toHaveBeenCalledWith({ to: "/system-settings/approvals/$changeId", params: { changeId: CHANGE_ID } }),
        );
    });

    it("offers Periksa Data after a lost answer and reloads the template data (DS-M07)", async () => {
        const invalidate = vi.spyOn(queryClient, "invalidateQueries");
        hooks.create.mutateAsync.mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        renderDetail(MAKER);
        openPanel();

        fillPanel();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Periksa Data" }));
        expect(invalidate).toHaveBeenCalledWith({ queryKey: ["settings.template"], type: "all" });
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });

    it("maps a 422 on an unknown placeholder to the body field (AC30)", async () => {
        hooks.create.mutateAsync.mockRejectedValue(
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
