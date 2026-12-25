/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseSettingsWorkflowDetailDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const hooks = vi.hoisted(() => ({
    detail: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    navigate: vi.fn(),
    // A leave attempt: the blocker mock answers "blocked" only when the form asks to block it.
    leaving: false,
    proceed: vi.fn(),
    reset: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => hooks.navigate,
    useBlocker: (options: { shouldBlockFn?: () => boolean }) => ({
        status: hooks.leaving && options.shouldBlockFn?.() ? "blocked" : "idle",
        proceed: hooks.proceed,
        reset: hooks.reset,
    }),
    Link: ({ children, to, params: _params, ...rest }: { children: React.ReactNode; to: string; params?: unknown }) => (
        <a href={to} {...rest}>
            {children}
        </a>
    ),
}));
// The read is a fake; the write hook is the real one, on a faked service (FS12).
vi.mock("@/features/settings/workflow/use.workflow", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/workflow/use.workflow")>()),
    useWorkflowDetail: () => hooks.detail,
}));
vi.mock("@/features/settings/workflow/workflow.service", () => ({ createVersion: vi.fn() }));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({
        data: { pages: [{ items: [{ id: COMPANY_ID, code: "CO1", name: "Perusahaan A", active: true }], page: 1, take: 20, total: 1 }] },
        isLoading: false,
        hasNextPage: false,
        fetchNextPage: vi.fn(),
    }),
}));

import { WorkflowVersionForm } from "@/features/settings/workflow/components/workflow-version-form";
import * as workflowService from "@/features/settings/workflow/workflow.service";

const createVersion = () => vi.mocked(workflowService.createVersion);
const KEY = expect.stringMatching(/^[0-9a-f-]{36}$/);

const COMPANY_ID = "5f1d6a8e-1a2b-4c3d-8e4f-5a6b7c8d9e0f";
const CHANGE_ID = "0e8f1c3a-7b2d-4c5e-9f10-2a3b4c5d6e7f";

const DETAIL: ResponseSettingsWorkflowDetailDTO = {
    key: "settings.change_approval",
    name: "Persetujuan perubahan pengaturan",
    current_version: null,
    has_pending_change: false,
    approver_permissions: ["settings:approve", "system:account:assign"],
    conditions: ["amount_over_limit"],
    earliest_effective_from: "2026-12-23",
};

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});
const MAKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.manage];
const GROUP_MAKER = [...MAKER, PERMISSIONS.company.accessAll];

function renderForm(permissions: string[]) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    // A new element each time, so a rerender reaches the form (React skips an identical element).
    const tree = () => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <WorkflowVersionForm workflowKey={DETAIL.key} />
            </JotaiProvider>
        </QueryClientProvider>
    );
    const view = render(tree());
    // A navigation attempt: the blocker mock now answers "blocked" if the form asks to block it.
    const leave = () => {
        hooks.leaving = true;
        view.rerender(tree());
    };
    return { store, leave };
}

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const pick = (comboName: RegExp, optionName: string) => {
    fireEvent.click(screen.getByRole("combobox", { name: comboName }));
    fireEvent.click(screen.getByRole("option", { name: optionName }));
};
const fillReason = (value: string) => fireEvent.change(screen.getByRole("textbox", { name: /Alasan/ }), { target: { value } });

beforeEach(() => {
    hooks.detail = { data: DETAIL, isLoading: false, isError: false, refetch: vi.fn() };
    createVersion().mockReset();
    hooks.navigate.mockReset();
    hooks.proceed.mockReset();
    hooks.reset.mockReset();
    hooks.leaving = false;
});
afterEach(() => vi.clearAllMocks());

describe("Workflow version form: Berlaku Untuk (AC48)", () => {
    it("offers Semua perusahaan only with company:access:all", () => {
        renderForm(GROUP_MAKER);

        fireEvent.click(screen.getByRole("combobox", { name: /Berlaku Untuk/ }));

        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual(["Semua perusahaan", "CO1 · Perusahaan A"]);
    });

    it("offers only companies in scope without company:access:all", () => {
        renderForm(MAKER);

        fireEvent.click(screen.getByRole("combobox", { name: /Berlaku Untuk/ }));

        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual(["CO1 · Perusahaan A"]);
    });
});

describe("Workflow version form: steps line items (AC28)", () => {
    it("starts with one step row and the footer actions Batal and Ajukan", () => {
        renderForm(GROUP_MAKER);

        expect(screen.getByRole("heading", { name: "Versi Baru — settings.change_approval" })).toBeTruthy();
        expect(screen.getAllByRole("combobox", { name: /Penyetuju/ })).toHaveLength(1);
        expect(screen.getByRole("button", { name: "Ajukan" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Batal" })).toBeTruthy();
    });

    it("adds a step row, and removes it again with Keluarkan", () => {
        renderForm(GROUP_MAKER);

        fireEvent.click(screen.getByRole("button", { name: "+ Tambah Langkah" }));
        expect(screen.getAllByRole("combobox", { name: /Penyetuju/ })).toHaveLength(2);

        fireEvent.click(screen.getAllByRole("button", { name: "Keluarkan" })[1]!);
        expect(screen.getAllByRole("combobox", { name: /Penyetuju/ })).toHaveLength(1);
    });

    it("keeps at least one step row", () => {
        renderForm(GROUP_MAKER);

        expect((screen.getByRole("button", { name: "Keluarkan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("blocks the submit without a reason and sends nothing", async () => {
        renderForm(GROUP_MAKER);

        pick(/Berlaku Untuk/, "Semua perusahaan");
        pick(/Penyetuju/, "settings:approve");
        pick(/Eskalasi Ke/, "system:account:assign");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });

    it("sends the steps in row order and opens the pending change on Ajukan", async () => {
        createVersion().mockResolvedValue({ id: CHANGE_ID } as never);
        renderForm(GROUP_MAKER);

        pick(/Berlaku Untuk/, "Semua perusahaan");
        pick(/Penyetuju/, "settings:approve");
        pick(/Eskalasi Ke/, "system:account:assign");
        fillReason("Tambah langkah kedua");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(1));
        expect(createVersion().mock.calls[0]).toEqual([
            "settings.change_approval",
            {
                company_id: null,
                effective_from: "2026-12-23",
                reason: "Tambah langkah kedua",
                steps: [
                    {
                        approver_kind: "PERMISSION",
                        approver_permission: "settings:approve",
                        condition: null,
                        time_limit_hours: 24,
                        escalation_permission: "system:account:assign",
                    },
                ],
                idempotency_key: KEY,
            },
        ]);
        await waitFor(() =>
            expect(hooks.navigate).toHaveBeenCalledWith({ to: "/system-settings/approvals/$changeId", params: { changeId: CHANGE_ID } }),
        );
    });

    it("sends the id of one company for a company version", async () => {
        createVersion().mockResolvedValue({ id: CHANGE_ID } as never);
        renderForm(MAKER);

        pick(/Berlaku Untuk/, "CO1 · Perusahaan A");
        pick(/Penyetuju/, "settings:approve");
        pick(/Eskalasi Ke/, "settings:approve");
        fillReason("Khusus perusahaan A");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(1));
        expect(createVersion().mock.calls[0]?.[1].company_id).toBe(COMPANY_ID);
    });
});

describe("Workflow version form: server errors", () => {
    it("maps a 422 detail to the field of one step row", async () => {
        createVersion().mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", {
                details: [{ path: "steps.0.approver_permission", message: "Penyetuju tidak dikenal" }],
            }),
        );
        renderForm(GROUP_MAKER);

        pick(/Berlaku Untuk/, "Semua perusahaan");
        pick(/Penyetuju/, "settings:approve");
        pick(/Eskalasi Ke/, "settings:approve");
        fillReason("Uji galat");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText("Penyetuju tidak dikenal")).toBeTruthy();
        expect(hooks.navigate).not.toHaveBeenCalled();
    });

    it("maps a 403 to Berlaku Untuk (AC48)", async () => {
        createVersion().mockRejectedValue(new ApiClientError(403, "Forbidden", { code: "FORBIDDEN" }));
        renderForm(GROUP_MAKER);

        pick(/Berlaku Untuk/, "Semua perusahaan");
        pick(/Penyetuju/, "settings:approve");
        pick(/Eskalasi Ke/, "settings:approve");
        fillReason("Uji akses");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText(/hanya untuk akun dengan akses semua perusahaan/i)).toBeTruthy();
        expect(hooks.navigate).not.toHaveBeenCalled();
    });

    it("shows the uncertain outcome and Kirim Ulang after a lost answer (DS-M07)", async () => {
        createVersion().mockRejectedValue(new ApiOutcomeUnknownError("network", new Error("offline")));
        renderForm(GROUP_MAKER);

        pick(/Berlaku Untuk/, "Semua perusahaan");
        pick(/Penyetuju/, "settings:approve");
        pick(/Eskalasi Ke/, "settings:approve");
        fillReason("Jawaban hilang");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });

    it("resends the same key and body with Kirim Ulang, and opens the change", async () => {
        createVersion()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockResolvedValueOnce({ id: CHANGE_ID } as never);
        renderForm(GROUP_MAKER);
        await loseTheAnswer();

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() =>
            expect(hooks.navigate).toHaveBeenCalledWith({ to: "/system-settings/approvals/$changeId", params: { changeId: CHANGE_ID } }),
        );
        expect(createVersion()).toHaveBeenCalledTimes(2);
        expect(createVersion().mock.calls[1]).toEqual(createVersion().mock.calls[0]);
    });
});

async function loseTheAnswer() {
    pick(/Berlaku Untuk/, "Semua perusahaan");
    pick(/Penyetuju/, "settings:approve");
    pick(/Eskalasi Ke/, "settings:approve");
    fillReason("Jawaban hilang");
    fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
    await screen.findByText("Status penyimpanan belum pasti");
}

describe("Workflow version form: leaving the page (DS-O05, DS-M07, FS12)", () => {
    beforeEach(() => createVersion().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline"))));

    it("asks the uncertain-outcome question, not Buang, when a leave is blocked while the outcome is uncertain", async () => {
        const { leave } = renderForm(GROUP_MAKER);
        await loseTheAnswer();

        leave();

        expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Buang" })).toBeNull();
        expect(hooks.proceed).not.toHaveBeenCalled();
    });

    it("asks the same question for Batal and keeps the attempt until it is confirmed", async () => {
        renderForm(GROUP_MAKER);
        await loseTheAnswer();

        fireEvent.click(screen.getByRole("button", { name: "Batal" }));

        expect(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
        expect(hooks.navigate).not.toHaveBeenCalled();
        fireEvent.click(screen.getByRole("button", { name: "Tutup" }));
        expect(hooks.navigate).toHaveBeenCalledWith({ to: "/system-settings/workflows/$key", params: { key: DETAIL.key } });
    });

    it("leaves only after the question is confirmed, and stays when it is cancelled", async () => {
        const { leave } = renderForm(GROUP_MAKER);
        await loseTheAnswer();
        leave();

        fireEvent.click(await screen.findByRole("button", { name: "Batal" }));
        await waitFor(() => expect(hooks.reset).toHaveBeenCalledTimes(1));
        expect(hooks.proceed).not.toHaveBeenCalled();

        leave();
        fireEvent.click(await screen.findByRole("button", { name: "Tutup" }));
        await waitFor(() => expect(hooks.proceed).toHaveBeenCalledTimes(1));
    });

    it("keeps Buang for a changed form whose outcome is not uncertain", async () => {
        createVersion().mockReset();
        const { leave } = renderForm(GROUP_MAKER);
        fillReason("Belum dikirim");

        leave();

        fireEvent.click(await screen.findByRole("button", { name: "Buang" }));
        expect(hooks.proceed).toHaveBeenCalledTimes(1);
    });
});

describe("Workflow version form: states (DS-G06)", () => {
    it("shows the error state with Coba Lagi when the process fails to load", () => {
        hooks.detail = { data: undefined, isLoading: false, isError: true, refetch: vi.fn() };
        renderForm(GROUP_MAKER);

        expect(screen.getByText("Workflow gagal dimuat.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    });
});

describe("Workflow version form: step kind (settings delta-time-off §1, A3)", () => {
    const withAtasan = (allows: boolean) => ({ ...DETAIL, allows_atasan: allows });

    it("StepEditorAtasanVisible: a process that allows Atasan offers the kind `Atasan Langsung` and `Pemegang Izin`", () => {
        hooks.detail = { data: withAtasan(true), isLoading: false, isError: false, refetch: vi.fn() };
        renderForm(GROUP_MAKER);

        fireEvent.click(screen.getByRole("combobox", { name: /Jenis Penyetuju/ }));

        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual(["Pemegang Izin", "Atasan Langsung"]);
    });

    it("StepEditorAtasanHidden: a process that does not allow Atasan shows no kind selector, for `false` and for an absent flag", () => {
        for (const data of [withAtasan(false), DETAIL]) {
            hooks.detail = { data, isLoading: false, isError: false, refetch: vi.fn() };
            renderForm(GROUP_MAKER);

            expect(screen.queryByRole("combobox", { name: /Jenis Penyetuju/ })).toBeNull();
            expect(screen.getAllByRole("combobox", { name: /Penyetuju/ })).toHaveLength(1);
            cleanup();
        }
    });

    it("hides the key select of an ATASAN step and shows what the step means", () => {
        hooks.detail = { data: withAtasan(true), isLoading: false, isError: false, refetch: vi.fn() };
        renderForm(GROUP_MAKER);

        pick(/Jenis Penyetuju/, "Atasan Langsung");

        expect(screen.queryByRole("combobox", { name: /^Penyetuju/ })).toBeNull();
        expect(screen.getByText("Penyetuju adalah atasan langsung karyawan pemohon.")).toBeTruthy();
    });

    it("StepEditorNullApproverPermission: an ATASAN step renders without a key and saves with the kind and a null key", async () => {
        hooks.detail = { data: withAtasan(true), isLoading: false, isError: false, refetch: vi.fn() };
        createVersion().mockResolvedValue({ id: CHANGE_ID } as never);
        renderForm(GROUP_MAKER);

        pick(/Berlaku Untuk/, "Semua perusahaan");
        pick(/Jenis Penyetuju/, "Atasan Langsung");
        pick(/Eskalasi Ke/, "system:account:assign");
        fillReason("Atasan langsung sebagai langkah pertama");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        await waitFor(() => expect(createVersion()).toHaveBeenCalledTimes(1));
        expect(createVersion().mock.calls[0]![1].steps).toEqual([
            { approver_kind: "ATASAN", approver_permission: null, condition: null, time_limit_hours: 24, escalation_permission: "system:account:assign" },
        ]);
    });

    it("keeps `Penyetuju wajib dipilih` for a PERMISSION step without a key", async () => {
        hooks.detail = { data: withAtasan(true), isLoading: false, isError: false, refetch: vi.fn() };
        renderForm(GROUP_MAKER);

        pick(/Berlaku Untuk/, "Semua perusahaan");
        pick(/Eskalasi Ke/, "system:account:assign");
        fillReason("Tanpa penyetuju");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText("Penyetuju wajib dipilih")).toBeTruthy();
        expect(createVersion()).not.toHaveBeenCalled();
    });
});
