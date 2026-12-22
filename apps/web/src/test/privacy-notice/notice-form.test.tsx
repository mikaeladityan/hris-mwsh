/** @vitest-environment jsdom */
// T39: the version form `/privacy-notice/new` and the draft edit mode (privacy-notice/ui.md → New version; P-AC1, P-AC6,
// P-AC9, P-AC31, P-AC34). The real form, field wrappers, schema, and dialog; fakes only for the write hooks, the lookups,
// and the router.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponsePrivacyNoticeVersionDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    create: vi.fn(),
    update: vi.fn(),
    navigate: vi.fn(),
    write: {
        uncertain: false, lockedByOther: false, isSaving: false,
        submit: vi.fn(), resend: vi.fn(), settle: vi.fn(), periksaData: vi.fn(),
    },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle", proceed: undefined, reset: undefined }),
    Link: ({ to, children, ...rest }: { to: string; children: ReactNode }) => createElement("a", { ...rest, href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/settings/lookup/use.lookup", () => {
    const feed = (items: Array<{ id: string; name: string }>) => ({ data: { pages: [{ items }] }, isLoading: false });
    return {
        useLookupCompanies: () => feed([{ id: "22222222-2222-4222-8222-222222222222", name: "PT Maju" }]),
        useLookupReferenceItems: () => feed([{ id: "33333333-3333-4333-8333-333333333333", name: "Tujuan Data" }]),
    };
});
vi.mock("@/features/privacy-notice/use.privacy-notice", () => ({
    useFormPrivacyNotice: () => ({
        create: { mutateAsync: mocks.create, isPending: false },
        update: { mutateAsync: mocks.update, isPending: false },
    }),
    usePrivacyNoticeSubmitSlot: () => ({}),
    useFormPrivacyNoticeSubmit: () => mocks.write,
}));

import { NoticeForm } from "@/features/privacy-notice/components/notice-form";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const ID = "11111111-1111-4111-8111-111111111111";
const draft = (patch: Partial<ResponsePrivacyNoticeVersionDTO> = {}): ResponsePrivacyNoticeVersionDTO => ({
    id: ID, version_no: null, title: "Kebijakan Privasi 2027", status: "DRAFT", material: null,
    companies: [{ id: "22222222-2222-4222-8222-222222222222", name: "PT Maju" }], current_step: null, published_at: null, ack_count: 0, audience_count: null,
    body: "Isi pemberitahuan", author: { id: "u1", name: "Sari" }, submitted_at: null, content_hash: null,
    employee_types: [], categories: [{ id: "33333333-3333-4333-8333-333333333333", name: "Tujuan Data" }], steps: [], history: [],
    approval_flow: {
        steps: [
            { step_order: 1, approver_permission: "privacy-notice:review:security", escalation_permission: null, time_limit_hours: 48 },
            { step_order: 2, approver_permission: "privacy-notice:review:legal", escalation_permission: null, time_limit_hours: null },
        ],
        warnings: [],
    },
    ack: null, can_decide: false, ...patch,
});

beforeEach(() => {
    Object.assign(mocks.write, { uncertain: false, lockedByOther: false, isSaving: false });
    for (const fn of [mocks.create, mocks.update, mocks.navigate, mocks.write.submit, mocks.write.resend, mocks.write.settle]) fn.mockReset();
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("NoticeForm: new version", () => {
    it("P-AC1 has Simpan and no Ajukan before the first save", () => {
        render(<NoticeForm />);
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Ajukan" })).toBeNull();
    });

    it("P-AC31 counts the characters of the body against the 20.000 limit", () => {
        render(<NoticeForm />);
        fireEvent.change(screen.getByLabelText(/Isi/), { target: { value: "Halo dunia" } });
        expect(screen.getByText("10/20000")).toBeTruthy();
    });

    it("P-AC1 shows the field errors and sends nothing when the required fields are empty", async () => {
        render(<NoticeForm />);
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Judul wajib diisi")).toBeTruthy();
        expect(screen.getByText("Isi wajib diisi")).toBeTruthy();
        expect(mocks.create).not.toHaveBeenCalled();
    });
});

describe("NoticeForm: draft edit", () => {
    it("P-AC1 saves the changed text with Simpan and sends the whole body to the update", async () => {
        mocks.update.mockResolvedValue(draft());
        render(<NoticeForm version={draft()} />);
        fireEvent.change(screen.getByLabelText(/Judul/), { target: { value: "Kebijakan Privasi 2028" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.update).toHaveBeenCalledTimes(1));
        expect(mocks.update.mock.calls[0][0]).toEqual({
            id: ID,
            body: { title: "Kebijakan Privasi 2028", body: "Isi pemberitahuan", company_ids: ["22222222-2222-4222-8222-222222222222"], employee_type_ids: [], category_ids: ["33333333-3333-4333-8333-333333333333"] },
        });
    });

    it("P-AC6 shows the flow preview with the warning for a step without an active holder", () => {
        render(<NoticeForm version={draft({ approval_flow: { steps: draft().approval_flow!.steps, warnings: [{ code: "NO_ACTIVE_HOLDER", step_order: 2 }] } })} />);
        const flow = screen.getByLabelText("Alur Peninjauan");
        expect(within(flow).getByText("Langkah 1")).toBeTruthy();
        expect(within(flow).getByText(/Langkah 2 belum punya penyetuju aktif/)).toBeTruthy();
    });

    it("P-AC9 blocks Ajukan for a draft without a category and sends nothing", async () => {
        render(<NoticeForm version={draft({ categories: [] })} />);
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        expect(await screen.findByText("Pilih minimal 1 kategori perubahan sebelum mengajukan.")).toBeTruthy();
        expect(screen.queryByRole("dialog")).toBeNull();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("asks to save first when the form has unsaved changes", async () => {
        render(<NoticeForm version={draft()} />);
        fireEvent.change(screen.getByLabelText(/Judul/), { target: { value: "Judul lain" } });
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        expect(await screen.findByText("Simpan perubahan dulu sebelum mengajukan.")).toBeTruthy();
        expect(screen.queryByRole("dialog")).toBeNull();
    });

    it("P-AC2 asks for confirmation with the step labels, then submits the version", async () => {
        mocks.write.submit.mockResolvedValue({ sent: true });
        render(<NoticeForm version={draft()} />);
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        const dialog = await screen.findByRole("dialog");
        expect(within(dialog).getByText(/teks tidak bisa diubah/)).toBeTruthy();
        fireEvent.click(within(dialog).getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledWith({ id: ID }));
    });

    it("P-AC6 names the step of a 422 WORKFLOW_STEP_NO_APPROVER in an alert", async () => {
        mocks.write.submit.mockRejectedValue(new ApiClientError(422, "x", { code: "WORKFLOW_STEP_NO_APPROVER", step_order: 2 }));
        render(<NoticeForm version={draft()} />);
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Ajukan" }));
        expect(await screen.findByText(/Langkah 2 belum punya penyetuju aktif\. Atur penyetuju/)).toBeTruthy();
        expect(mocks.write.settle).toHaveBeenCalled();
    });

    it("P-AC34 after a lost answer the fields are read-only and the button says Kirim Ulang, which resends", async () => {
        mocks.write.uncertain = true;
        mocks.write.resend.mockResolvedValue({ sent: true });
        render(<NoticeForm version={draft()} />);
        expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
        // The fields sit in a disabled fieldset: the property `disabled` stays false, the pseudo-class matches.
        expect(screen.getByLabelText(/Judul/).matches(":disabled")).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.write.resend).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("shows the header menu that the detail page passes", () => {
        render(<NoticeForm version={draft()} headerExtra={<button type="button">Lainnya</button>} />);
        expect(screen.getByRole("button", { name: "Lainnya" })).toBeTruthy();
    });
});
