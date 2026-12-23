/** @vitest-environment jsdom */
// T27: the wizard `/employee/import` (employee/ui.md → Import wizard; AC64, AC72, AC84, AC96 UI): the step comes from the
// batch, step 3 Ajukan is the read-only summary. The real wizard and the real step 3; stubs for steps 1 and 2.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Component, createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    batch: { data: undefined as unknown, error: null as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    submit: vi.fn(),
    submitPending: false,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    notFound: () => ({ isNotFound: true }),
}));
vi.mock("@/features/employee/import/use.import", () => ({
    useImportBatch: () => mocks.batch,
}));
vi.mock("@/features/employee/import/use.import-form", () => ({
    useActionImportBatch: () => ({ submit: { mutate: mocks.submit, isPending: mocks.submitPending } }),
}));
// Steps 1 and 2 have their own tests (`import-step-upload.test.tsx`, `import-step-review.test.tsx`).
vi.mock("@/features/employee/import/components/import-step-upload", () => ({
    ImportStepUpload: ({ onUploaded }: { onUploaded: (id: string) => void }) =>
        createElement("button", { type: "button", onClick: () => onUploaded("b-new") }, "STEP-1"),
}));
vi.mock("@/features/employee/import/components/import-step-review", () => ({
    ImportStepReview: ({ onNext, onRestart }: { onNext: () => void; onRestart: () => void }) =>
        createElement("div", null, createElement("span", null, "STEP-2"), createElement("button", { type: "button", onClick: onNext }, "next"), createElement("button", { type: "button", onClick: onRestart }, "restart")),
}));

import { ImportWizard } from "@/features/employee/import/components/import-wizard";

class Boundary extends Component<{ children: ReactNode }, { caught: unknown }> {
    state = { caught: null as unknown };
    static getDerivedStateFromError(caught: unknown) {
        return { caught };
    }
    render() {
        return this.state.caught ? <p data-testid="caught">{JSON.stringify(this.state.caught)}</p> : this.props.children;
    }
}

const batch = (overrides: Partial<ResponseEmployeeImportBatchDTO> = {}): ResponseEmployeeImportBatchDTO =>
    ({
        id: "b-1",
        reference: "IMP-3F9A12BC",
        status: "STAGED",
        uploaded_by_me: true,
        content_hash: "hash-1",
        total_rows: 120,
        ready_rows: 110,
        duplicate_rows: 6,
        warning_rows: 0,
        error_rows: 0,
        resign_count: 4,
        file_number_count: 100,
        auto_number_count: 10,
        new_position_count: 0,
        new_jabatan_count: 0,
        companies: [
            { id: "c1", code: "MDL", name: "PT Mandala" },
            { id: "c2", code: "FLB", name: "PT Flora" },
        ],
        template_version: 2,
        ...overrides,
    }) as ResponseEmployeeImportBatchDTO;

// `null` means no batch in the URL (a default value would swallow `undefined`).
const renderWizard = (batchId: string | null = "b-1") => {
    const handlers = { onUploaded: vi.fn(), onRestart: vi.fn(), onSubmitted: vi.fn() };
    render(
        <Boundary>
            <ImportWizard batchId={batchId ?? undefined} {...handlers} />
        </Boundary>,
    );
    return handlers;
};

const goToStep3 = () => {
    fireEvent.click(screen.getByRole("button", { name: "next" }));
};

beforeEach(() => {
    Object.assign(mocks.batch, { data: batch(), error: null, isLoading: false, isError: false });
    mocks.submitPending = false;
    vi.clearAllMocks();
});
afterEach(cleanup);

describe("wizard step from the batch (T27; AC84 UI)", () => {
    it("no batch: step 1, and the upload reports the new batch id", () => {
        const { onUploaded } = renderWizard(null);
        fireEvent.click(screen.getByRole("button", { name: "STEP-1" }));
        expect(onUploaded).toHaveBeenCalledWith("b-new");
    });

    it("AC84 UI: the uploader of a STAGED batch sees step 2", () => {
        renderWizard();
        expect(screen.getByText("STEP-2")).toBeTruthy();
    });

    it("AC84 UI: another account gets the standard not-found page and no wizard step", () => {
        mocks.batch.data = batch({ uploaded_by_me: false });
        renderWizard();
        expect(screen.getByTestId("caught").textContent).toContain("isNotFound");
        expect(screen.queryByText("STEP-2")).toBeNull();
    });

    it("AC84 UI: a SUBMITTED batch is not-found for its uploader too", () => {
        mocks.batch.data = batch({ status: "SUBMITTED" });
        renderWizard();
        expect(screen.getByTestId("caught").textContent).toContain("isNotFound");
    });

    it("AC84 UI: a 404 of the batch is not-found", () => {
        Object.assign(mocks.batch, { data: undefined, isError: true, error: new ApiClientError(404, "Not found") });
        renderWizard();
        expect(screen.getByTestId("caught").textContent).toContain("isNotFound");
    });

    it("shows a retry control for another load error", () => {
        Object.assign(mocks.batch, { data: undefined, isError: true, error: new ApiClientError(500, "x") });
        renderWizard();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.batch.refetch).toHaveBeenCalledTimes(1);
    });

    it("restart goes back to step 1 through onRestart", () => {
        const { onRestart } = renderWizard();
        fireEvent.click(screen.getByRole("button", { name: "restart" }));
        expect(onRestart).toHaveBeenCalledTimes(1);
    });
});

describe("step 3 Ajukan (T27; AC64, AC72, AC96 UI)", () => {
    it("shows the summary lines of ui.md", () => {
        mocks.batch.data = batch({ new_position_count: 1, new_jabatan_count: 1 });
        renderWizard();
        goToStep3();
        const summary = screen.getByTestId("import-summary");
        for (const text of [
            "Karyawan baru 110",
            "Dilewati (duplikat) 6",
            "Perusahaan: MDL, FLB",
            "Posisi baru 1, Jabatan baru 1 (tanpa hak akses)",
            "Karyawan nonaktif (resign) 4",
            "Nomor dari file 100, nomor otomatis 10",
        ]) {
            expect(summary.textContent).toContain(text);
        }
    });

    it("AC96 UI: the new-position line is hidden when the publish creates none", () => {
        renderWizard();
        goToStep3();
        expect(screen.getByTestId("import-summary").textContent).not.toContain("Posisi baru");
    });

    it("AC72 UI: Ajukan stays disabled until the one checkbox is ticked, then submits with the hash and the acknowledgement", () => {
        mocks.batch.data = batch({ warning_rows: 3, new_jabatan_count: 1 });
        const { onSubmitted } = renderWizard();
        goToStep3();
        const submitButton = screen.getByRole("button", { name: "Ajukan" }) as HTMLButtonElement;
        expect(submitButton.disabled).toBe(true);
        const checkbox = screen.getByRole("checkbox", { name: /Saya sudah memeriksa 3 peringatan dan 1 jabatan baru/ });
        fireEvent.click(checkbox);
        expect(submitButton.disabled).toBe(false);

        mocks.submit.mockImplementation((_body, options) => options.onSuccess({ id: "b-1" }));
        fireEvent.click(submitButton);
        expect(mocks.submit.mock.calls[0][0]).toEqual({ content_hash: "hash-1", warnings_acknowledged: true });
        expect(onSubmitted).toHaveBeenCalledWith("b-1");
    });

    it("shows no checkbox and sends warnings_acknowledged false when there is no warning", () => {
        renderWizard();
        goToStep3();
        expect(screen.queryByRole("checkbox")).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        expect(mocks.submit.mock.calls[0][0]).toEqual({ content_hash: "hash-1", warnings_acknowledged: false });
    });

    it("AC64 UI: with an error row Ajukan is disabled and an Alert gives the reason", () => {
        mocks.batch.data = batch({ error_rows: 2 });
        renderWizard();
        goToStep3();
        expect((screen.getByRole("button", { name: "Ajukan" }) as HTMLButtonElement).disabled).toBe(true);
        expect(screen.getByRole("alert").textContent).toContain("Ada 2 baris error");
    });

    it("AC64 UI: with no creatable row Ajukan is disabled with the reason Tidak ada baris baru untuk dibuat", () => {
        mocks.batch.data = batch({ ready_rows: 0, duplicate_rows: 120 });
        renderWizard();
        goToStep3();
        expect((screen.getByRole("button", { name: "Ajukan" }) as HTMLButtonElement).disabled).toBe(true);
        expect(screen.getByRole("alert").textContent).toContain("Tidak ada baris baru untuk dibuat");
    });

    it("q06-F1: a new batch id in the URL opens step 2, not the step of the earlier batch", () => {
        const handlers = { onUploaded: vi.fn(), onRestart: vi.fn(), onSubmitted: vi.fn() };
        const { rerender } = render(
            <Boundary>
                <ImportWizard batchId="b-1" {...handlers} />
            </Boundary>,
        );
        goToStep3();
        expect(screen.getByRole("button", { name: "Ajukan" })).toBeTruthy();
        rerender(
            <Boundary>
                <ImportWizard batchId="b-2" {...handlers} />
            </Boundary>,
        );
        expect(screen.getByText("STEP-2")).toBeTruthy();
    });

    it("Kembali goes back to step 2", () => {
        renderWizard();
        goToStep3();
        fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
        expect(screen.getByText("STEP-2")).toBeTruthy();
    });
});
