/** @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import type {
    ResponseSettingsTemplateDTO,
    ResponseSettingsWorkflowDTO,
    ResponseSettingsWorkflowDetailDTO,
    ResponseSettingsWorkflowVersionDetailDTO,
    ResponseSettingsWorkflowVersionListDTO,
} from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

type ResponseSettingsWorkflowVersionDTO = ResponseSettingsWorkflowVersionListDTO["items"][number];

type Feed = {
    data: unknown; isLoading: boolean; isError: boolean; isFetching: boolean;
    hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage: () => void; refetch: () => void;
};
const feed = (data?: unknown): Feed => ({
    data, isLoading: false, isError: false, isFetching: false,
    hasNextPage: false, isFetchingNextPage: false, fetchNextPage: vi.fn(), refetch: vi.fn(),
});
const page = <T,>(items: T[]) => ({ pages: [{ items, page: 1, take: 50, total: items.length }] });

const hooks = vi.hoisted(() => ({
    workflowList: undefined as unknown as Feed,
    templateList: undefined as unknown as Feed,
    detail: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    versions: undefined as unknown as Feed,
    versionDetail: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    versionDetailId: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ children, to, params: _params, ...rest }: { children: React.ReactNode; to: string; params?: unknown }) => (
        <a href={to} {...rest}>
            {children}
        </a>
    ),
}));
vi.mock("@/features/settings/workflow/use.workflow", () => ({
    useWorkflowList: () => hooks.workflowList,
    useWorkflowDetail: () => hooks.detail,
    useWorkflowVersions: () => hooks.versions,
    useWorkflowVersionDetail: (_key: string, versionId: string | undefined) => {
        hooks.versionDetailId(versionId);
        return hooks.versionDetail;
    },
}));
vi.mock("@/features/settings/template/use.template", () => ({
    useTemplateList: () => hooks.templateList,
}));

import { TemplateList } from "@/features/settings/template/components/template-list";
import { WorkflowDetail } from "@/features/settings/workflow/components/workflow-detail";
import { WorkflowList } from "@/features/settings/workflow/components/workflow-list";

const V1 = "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d";
const V2 = "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e";

const WORKFLOW: ResponseSettingsWorkflowDTO = {
    key: "settings.change_approval",
    name: "Persetujuan perubahan pengaturan",
    current_version: { id: V1, effective_from: "2026-10-01", step_count: 2 },
    has_pending_change: true,
};
const DETAIL: ResponseSettingsWorkflowDetailDTO = {
    ...WORKFLOW,
    approver_permissions: ["settings:approve"],
    conditions: [],
    earliest_effective_from: "2026-12-23",
};
const version = (patch: Partial<ResponseSettingsWorkflowVersionDTO>): ResponseSettingsWorkflowVersionDTO => ({
    id: V1,
    process_key: WORKFLOW.key,
    company: null,
    effective_from: "2026-10-01",
    effective_to: null,
    status: "effective",
    created_by: { id: "3c4d5e6f-7a8b-4c9d-8e0f-2a3b4c5d6e7f", name: "Maker" },
    pending_change_id: null,
    ...patch,
});
const VERSION_DETAIL: ResponseSettingsWorkflowVersionDetailDTO = {
    ...version({}),
    steps: [
        { order: 1, approver_permission: "settings:approve", condition: null, time_limit_hours: 24, escalation_permission: "system:account:assign" },
        { order: 2, approver_permission: "system:account:assign", condition: "amount_over_limit", time_limit_hours: 48, escalation_permission: "settings:approve" },
    ],
};
const TEMPLATE: ResponseSettingsTemplateDTO = {
    key: "settings.change_submitted",
    name: "Perubahan diajukan",
    kind: "notification",
    current_version: { id: V2, effective_from: "2026-10-01" },
    has_pending_change: false,
};

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});
const READER = [PERMISSIONS.settings.read];
const MAKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.manage];

function withUser(permissions: string[], ui: React.ReactElement) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    return render(<JotaiProvider store={store}>{ui}</JotaiProvider>);
}

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

beforeEach(() => {
    hooks.workflowList = feed(page([WORKFLOW]));
    hooks.templateList = feed(page([TEMPLATE]));
    hooks.detail = { data: DETAIL, isLoading: false, isError: false, refetch: vi.fn() };
    hooks.versions = feed(page([version({}), version({ id: V2, company: { id: "4d5e6f7a-8b9c-4d0e-9f1a-3b4c5d6e7f80", code: "CO1", name: "Perusahaan A" }, status: "scheduled", effective_from: "2027-01-01" })]));
    hooks.versionDetail = { data: VERSION_DETAIL, isLoading: false, isError: false, refetch: vi.fn() };
    hooks.versionDetailId.mockReset();
});
afterEach(() => vi.clearAllMocks());

describe("Workflow list", () => {
    it("shows the process key first, then the name, version date, and step count", () => {
        withUser(READER, <WorkflowList search={{}} onSearchChange={vi.fn()} />);

        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers.slice(0, 5)).toEqual(["Proses", "Nama", "Versi Berlaku", "Jumlah Langkah", "Menunggu Persetujuan"]);
        expect(screen.getByText("settings.change_approval")).toBeTruthy();
        expect(screen.getByText("Persetujuan perubahan pengaturan")).toBeTruthy();
    });

    it("shows the empty state, and the search empty state with a reset", () => {
        hooks.workflowList = feed(page([]));
        const { unmount } = withUser(READER, <WorkflowList search={{}} onSearchChange={vi.fn()} />);
        expect(screen.getByText("Belum ada workflow")).toBeTruthy();
        expect(screen.getByText("Workflow ditambahkan oleh modul fitur.")).toBeTruthy();
        unmount();

        withUser(READER, <WorkflowList search={{ search: "zzz" }} onSearchChange={vi.fn()} />);
        expect(screen.getByText("Workflow tidak ditemukan")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Reset Filter" })).toBeTruthy();
    });

    it("shows the error state with Coba Lagi", () => {
        hooks.workflowList = { ...feed(), isError: true };
        withUser(READER, <WorkflowList search={{}} onSearchChange={vi.fn()} />);

        expect(screen.getByText("Workflow gagal dimuat.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    });
});

describe("Template list", () => {
    it("shows the key first, then the name, kind, and version date", () => {
        withUser(READER, <TemplateList search={{}} onSearchChange={vi.fn()} />);

        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers.slice(0, 5)).toEqual(["Kunci", "Nama", "Jenis", "Versi Berlaku", "Menunggu Persetujuan"]);
        expect(screen.getByText("Notifikasi")).toBeTruthy();
    });

    it("shows the empty state and the error state", () => {
        hooks.templateList = feed(page([]));
        const { unmount } = withUser(READER, <TemplateList search={{}} onSearchChange={vi.fn()} />);
        expect(screen.getByText("Belum ada template")).toBeTruthy();
        unmount();

        hooks.templateList = { ...feed(), isError: true };
        withUser(READER, <TemplateList search={{}} onSearchChange={vi.fn()} />);
        expect(screen.getByText("Template gagal dimuat.")).toBeTruthy();
    });

    it("shows the second line of the empty state, without an action (ui.md States)", () => {
        hooks.templateList = feed(page([]));
        withUser(READER, <TemplateList search={{}} onSearchChange={vi.fn()} />);

        expect(screen.getByText("Belum ada template")).toBeTruthy();
        expect(screen.getByText("Template ditambahkan oleh modul fitur.")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Reset Filter" })).toBeNull();
    });

    it.each([
        ["a search", { search: "zzz" }],
        ["a Jenis filter", { kind: "notification" as const }],
    ])("shows 'Template tidak ditemukan' with %s, and Reset Filter clears both filters", (_, search) => {
        hooks.templateList = feed(page([]));
        const onSearchChange = vi.fn();
        withUser(READER, <TemplateList search={search} onSearchChange={onSearchChange} />);

        expect(screen.getByText("Template tidak ditemukan")).toBeTruthy();
        expect(screen.queryByText("Template ditambahkan oleh modul fitur.")).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Reset Filter" }));
        expect(onSearchChange).toHaveBeenCalledWith({ search: undefined, kind: undefined });
    });

    it("calls refetch from Coba Lagi in the error state", () => {
        hooks.templateList = { ...feed(), isError: true };
        withUser(READER, <TemplateList search={{}} onSearchChange={vi.fn()} />);

        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(hooks.templateList.refetch).toHaveBeenCalledTimes(1);
    });

    it("shows the table skeleton while the list loads", () => {
        hooks.templateList = { ...feed(), isLoading: true };
        withUser(READER, <TemplateList search={{}} onSearchChange={vi.fn()} />);

        expect(document.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
        expect(screen.queryByText("Belum ada template")).toBeNull();
    });
});

describe("Workflow list: loading state", () => {
    it("shows the table skeleton while the list loads", () => {
        hooks.workflowList = { ...feed(), isLoading: true };
        withUser(READER, <WorkflowList search={{}} onSearchChange={vi.fn()} />);

        expect(document.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
        expect(screen.queryByText("Belum ada workflow")).toBeNull();
    });
});

describe("Workflow detail (AC28)", () => {
    it("lists the versions with Semua perusahaan or the company name", () => {
        withUser(READER, <WorkflowDetail workflowKey={WORKFLOW.key} />);

        expect(screen.getByText("Semua perusahaan")).toBeTruthy();
        expect(screen.getByText("Perusahaan A")).toBeTruthy();
    });

    it("shows the steps of the first version as line items, with Selalu for an empty condition", () => {
        withUser(READER, <WorkflowDetail workflowKey={WORKFLOW.key} />);

        expect(hooks.versionDetailId).toHaveBeenLastCalledWith(V1);
        expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual(
            expect.arrayContaining(["Urutan", "Penyetuju", "Kondisi", "Batas Waktu", "Eskalasi Ke"]),
        );
        expect(screen.getByText("Selalu")).toBeTruthy();
        expect(screen.getByText("amount_over_limit")).toBeTruthy();
        expect(screen.getByText("48 jam")).toBeTruthy();
    });

    it("loads the steps of another version when its row is chosen", () => {
        withUser(READER, <WorkflowDetail workflowKey={WORKFLOW.key} />);

        fireEvent.click(screen.getByRole("button", { name: /Perusahaan A/ }));

        expect(hooks.versionDetailId).toHaveBeenLastCalledWith(V2);
    });

    it("shows + Tambah Versi only with settings:manage", () => {
        const { unmount } = withUser(READER, <WorkflowDetail workflowKey={WORKFLOW.key} />);
        expect(screen.queryByText("+ Tambah Versi")).toBeNull();
        unmount();

        withUser(MAKER, <WorkflowDetail workflowKey={WORKFLOW.key} />);
        expect(screen.getByText("+ Tambah Versi")).toBeTruthy();
    });

    it("shows the empty state of the steps and the error state of the versions", () => {
        hooks.versions = feed(page([]));
        const { unmount } = withUser(MAKER, <WorkflowDetail workflowKey={WORKFLOW.key} />);
        expect(screen.getByText("Belum ada versi")).toBeTruthy();
        unmount();

        hooks.versions = { ...feed(), isError: true };
        withUser(READER, <WorkflowDetail workflowKey={WORKFLOW.key} />);
        expect(screen.getByText("Versi gagal dimuat.")).toBeTruthy();
    });
});
