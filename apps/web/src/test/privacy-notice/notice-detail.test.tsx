/** @vitest-environment jsdom */
// T39: the version detail `/privacy-notice/$id` (privacy-notice/ui.md → Detail; P-AC1, P-AC4, P-AC27, P-AC31, P-AC33). The
// real page, tables, and dialogs; fakes only for the data hooks, the router link, and the draft form (its own test is
// `notice-form.test.tsx`).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponsePrivacyNoticeVersionDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    detail: { data: undefined as unknown, isError: false, error: null as unknown, refetch: vi.fn() },
    approve: vi.fn(),
    remove: vi.fn(),
    reject: vi.fn(),
    navigate: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    Link: ({ to, children, ...rest }: { to: string; children: ReactNode }) => createElement("a", { ...rest, href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/privacy-notice/components/notice-form", () => ({
    NoticeForm: ({ headerExtra }: { headerExtra?: ReactNode }) => createElement("div", null, "Formulir ubah draf", headerExtra),
}));
vi.mock("@/features/privacy-notice/use.privacy-notice", () => ({
    usePrivacyNoticeVersion: () => mocks.detail,
    useActionPrivacyNotice: () => ({
        approve: { mutateAsync: mocks.approve, isPending: false },
        remove: { mutateAsync: mocks.remove, isPending: false },
        reject: { mutateAsync: mocks.reject, isPending: false },
    }),
}));

import { NoticeDetail } from "@/features/privacy-notice/components/notice-detail";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const ID = "11111111-1111-4111-8111-111111111111";
const AUTHOR = { id: "u-author", name: "Sari" };

const version = (patch: Partial<ResponsePrivacyNoticeVersionDTO> = {}): ResponsePrivacyNoticeVersionDTO => ({
    id: ID, version_no: 4, title: "Kebijakan Privasi 2027", status: "IN_REVIEW", material: true,
    companies: [{ id: "c1", name: "PT Maju" }], current_step: 2, published_at: null, ack_count: 0, audience_count: null,
    body: "Baris satu\nBaris dua", author: AUTHOR, submitted_at: "2026-12-20T03:00:00.000Z", content_hash: "a".repeat(64),
    employee_types: [], categories: [{ id: "k1", name: "Tujuan Data" }],
    steps: [
        { round: 1, step_order: 1, approver_permission: "privacy-notice:review:security", status: "APPROVED", due_at: null, decided_by: { id: "u-sec", name: "Dedi" }, decided_at: "2026-12-21T03:00:00.000Z" },
        { round: 1, step_order: 2, approver_permission: "privacy-notice:review:legal", status: "WAITING", due_at: "2026-12-30T03:00:00.000Z", decided_by: null, decided_at: null },
        { round: 1, step_order: 3, approver_permission: "privacy-notice:approve", status: "WAITING", due_at: null, decided_by: null, decided_at: null },
    ],
    history: [{ round: 1, step_order: 1, actor: { id: "u-sec", name: "Dedi" }, decision: "APPROVED", reason: null, decided_at: "2026-12-21T03:00:00.000Z" }],
    approval_flow: null, ack: null, can_decide: true, ...patch,
});

function renderDetail(permissions: string[], userId = "u-reviewer") {
    const store = createStore();
    store.set(currentUserAtom, {
        id: userId, email: "me@example.test", status: "ACTIVE", role: "hr", permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return render(
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
            <JotaiProvider store={store}>
                <NoticeDetail id={ID} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const READER = [PERMISSIONS.privacyNotice.read];
const REVIEWER = [PERMISSIONS.privacyNotice.read, PERMISSIONS.privacyNotice.reviewLegal];
const AUTHOR_KEYS = [PERMISSIONS.privacyNotice.read, PERMISSIONS.privacyNotice.manage, PERMISSIONS.privacyNotice.reviewLegal];

beforeEach(() => {
    Object.assign(mocks.detail, { data: version(), isError: false, error: null });
    for (const fn of [mocks.approve, mocks.remove, mocks.reject]) fn.mockReset();
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("NoticeDetail: display", () => {
    it("shows the title, the number, the status, and the five key facts", () => {
        renderDetail(READER);
        expect(screen.getByRole("heading", { name: "Versi 4 — Kebijakan Privasi 2027" })).toBeTruthy();
        expect(screen.getByText("Dalam Peninjauan")).toBeTruthy();
        const facts = screen.getByLabelText("Ringkasan Versi");
        for (const text of ["PT Maju", "Sari"]) expect(within(facts).getByText(text)).toBeTruthy();
        // The label "Material" and its value "Material" both show.
        expect(within(facts).getAllByText("Material")).toHaveLength(2);
    });

    it("P-AC31 shows the body as escaped plain text, not as markup", () => {
        Object.assign(mocks.detail, { data: version({ body: "<script>alert(1)</script>\n<b>tebal</b>" }) });
        const { container } = renderDetail(READER);
        expect(container.querySelector("script")).toBeNull();
        expect(container.querySelector("b")).toBeNull();
        expect(screen.getByText(/<script>alert\(1\)<\/script>/)).toBeTruthy();
    });

    it("P-AC33 lists every decision of the history with its actor and reason", () => {
        Object.assign(mocks.detail, {
            data: version({
                history: [
                    { round: 1, step_order: 1, actor: { id: "u-sec", name: "Dedi" }, decision: "REJECTED", reason: "Kurang jelas", decided_at: "2026-12-10T03:00:00.000Z" },
                    { round: 2, step_order: 1, actor: { id: "u-sec", name: "Dedi" }, decision: "APPROVED", reason: null, decided_at: "2026-12-21T03:00:00.000Z" },
                ],
            }),
        });
        renderDetail(READER);
        const history = screen.getByLabelText("Riwayat");
        expect(within(history).getByText("Kurang jelas")).toBeTruthy();
        expect(within(history).getByText("Ditolak")).toBeTruthy();
        expect(within(history).getByText("1 (putaran 2)")).toBeTruthy();
    });

    it("shows the waiting step in an alert while the version is in review", () => {
        renderDetail(READER);
        expect(screen.getByText(/Menunggu keputusan langkah 2/)).toBeTruthy();
    });

    it("P-AC27 shows the acknowledgement summary for a published version only", () => {
        Object.assign(mocks.detail, { data: version({ status: "PUBLISHED", published_at: "2026-12-22T03:00:00.000Z", ack: { ack_count: 7, audience_count: 10, not_acknowledged_count: 3 }, can_decide: false }) });
        const { unmount } = renderDetail(READER);
        const ack = screen.getByLabelText("Pengakuan");
        expect(within(ack).getByText("7")).toBeTruthy();
        expect(within(ack).getByText("3")).toBeTruthy();
        unmount();
        cleanup();
        Object.assign(mocks.detail, { data: version() });
        renderDetail(READER);
        expect(screen.queryByLabelText("Pengakuan")).toBeNull();
    });
});

describe("NoticeDetail: decision footer", () => {
  it("P-AC4 shows Setujui and Tolak to a reviewer who is not the author", () => {
        renderDetail(REVIEWER);
        expect(screen.getByRole("button", { name: "Setujui" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Tolak" })).toBeTruthy();
    });

    it("P-AC4 hides Setujui and Tolak from the author, even with the step key", () => {
        renderDetail(AUTHOR_KEYS, AUTHOR.id);
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
    });

    it("hides the pair from a reader without a review key, and when the API says can_decide is false", () => {
        const { unmount } = renderDetail(READER);
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        unmount();
        cleanup();
        Object.assign(mocks.detail, { data: version({ can_decide: false }) });
        renderDetail(REVIEWER);
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
    });

    it("FS01 a user with can_decide true but without a review key (and a manage-only author-less user) sees no Setujui and no Tolak", () => {
        Object.assign(mocks.detail, { data: version({ can_decide: true }) });
        const { unmount } = renderDetail(READER);
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
        unmount();
        cleanup();
        renderDetail([PERMISSIONS.privacyNotice.read, PERMISSIONS.privacyNotice.manage]);
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
    });

    it("FS01 each of the three review keys shows the pair when can_decide is true", () => {
        for (const key of [PERMISSIONS.privacyNotice.reviewSecurity, PERMISSIONS.privacyNotice.reviewLegal, PERMISSIONS.privacyNotice.approve]) {
            const { unmount } = renderDetail([PERMISSIONS.privacyNotice.read, key]);
            expect(screen.getByRole("button", { name: "Setujui" })).toBeTruthy();
            expect(screen.getByRole("button", { name: "Tolak" })).toBeTruthy();
            unmount();
            cleanup();
        }
    });

    it("P-AC4 approve sends the id; at the last step the dialog says the version will be published", async () => {
        Object.assign(mocks.detail, {
            data: version({
                steps: version().steps.map((step) => (step.step_order < 3 ? { ...step, status: "APPROVED" as const } : step)),
            }),
        });
        mocks.approve.mockResolvedValue({});
        renderDetail([PERMISSIONS.privacyNotice.read, PERMISSIONS.privacyNotice.approve]);
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        expect(await screen.findByText(/Versi akan dipublikasikan dan karyawan diberi tahu/)).toBeTruthy();
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Setujui" }));
        await vi.waitFor(() => expect(mocks.approve).toHaveBeenCalledWith(ID));
    });

    it("P-AC10 shows the 409 STEP_NOT_CURRENT text in the dialog and keeps it open", async () => {
        const { ApiClientError } = await import("@/lib/api-error");
        mocks.approve.mockRejectedValue(new ApiClientError(409, "x", { code: "STEP_NOT_CURRENT" }));
        renderDetail(REVIEWER);
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Setujui" }));
        expect(await screen.findByText(/Langkah ini bukan langkah yang sedang berjalan/)).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("P-AC3 Tolak asks a required reason and sends it", async () => {
        mocks.reject.mockResolvedValue({});
        renderDetail(REVIEWER);
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));
        const dialog = await screen.findByRole("dialog");
        fireEvent.click(within(dialog).getByRole("button", { name: "Tolak" }));
        expect(await within(dialog).findByText(/wajib/i)).toBeTruthy();
        expect(mocks.reject).not.toHaveBeenCalled();
        fireEvent.change(within(dialog).getByLabelText(/Alasan/), { target: { value: "Perlu revisi" } });
        fireEvent.click(within(dialog).getByRole("button", { name: "Tolak" }));
        await vi.waitFor(() => expect(mocks.reject).toHaveBeenCalledWith({ id: ID, body: { reason: "Perlu revisi" } }));
    });
});

describe("NoticeDetail: draft", () => {
    const draft = (patch: Partial<ResponsePrivacyNoticeVersionDTO> = {}) =>
        version({ status: "DRAFT", version_no: null, material: null, current_step: null, submitted_at: null, content_hash: null, steps: [], history: [], can_decide: false, ...patch });

    it("P-AC1 opens a draft in edit mode for a holder of privacy-notice:manage", () => {
        Object.assign(mocks.detail, { data: draft() });
        renderDetail(AUTHOR_KEYS, AUTHOR.id);
        expect(screen.getByText("Formulir ubah draf")).toBeTruthy();
    });

    it("P-AC1 shows a draft as read-only for a reader without manage, with no form and no actions", () => {
        Object.assign(mocks.detail, { data: draft() });
        renderDetail(READER);
        expect(screen.queryByText("Formulir ubah draf")).toBeNull();
        expect(screen.getByRole("heading", { name: "Versi Draf — Kebijakan Privasi 2027" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Lainnya" })).toBeNull();
    });

    it("P-AC1 offers Hapus Draf only for a draft that was never submitted", async () => {
        Object.assign(mocks.detail, { data: draft() });
        const { unmount } = renderDetail(AUTHOR_KEYS, AUTHOR.id);
        fireEvent.pointerDown(screen.getByRole("button", { name: "Lainnya" }), { button: 0, ctrlKey: false });
        expect(await screen.findByText("Hapus Draf")).toBeTruthy();
        unmount();
        cleanup();
        // A draft that came back from a rejection has a number and a history: its history is evidence (BR22).
        Object.assign(mocks.detail, {
            data: draft({ version_no: 3, history: [{ round: 1, step_order: 1, actor: null, decision: "REJECTED", reason: "x", decided_at: "2026-12-10T03:00:00.000Z" }] }),
        });
        renderDetail(AUTHOR_KEYS, AUTHOR.id);
        expect(screen.queryByRole("button", { name: "Lainnya" })).toBeNull();
    });

    it("P-AC1 deletes a draft after the confirm dialog and returns to the list", async () => {
        Object.assign(mocks.detail, { data: draft() });
        mocks.remove.mockResolvedValue(null);
        renderDetail(AUTHOR_KEYS, AUTHOR.id);
        fireEvent.pointerDown(screen.getByRole("button", { name: "Lainnya" }), { button: 0, ctrlKey: false });
        fireEvent.click(await screen.findByText("Hapus Draf"));
        const dialog = await screen.findByRole("dialog");
        expect(within(dialog).getByText(/Kebijakan Privasi 2027/)).toBeTruthy();
        fireEvent.click(within(dialog).getByRole("button", { name: "Hapus Draf" }));
        await vi.waitFor(() => expect(mocks.remove).toHaveBeenCalledWith(ID));
        await vi.waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/privacy-notice" }));
    });

    it("P-AC1 a 409 ALREADY_SUBMITTED on Hapus Draf shows an Alert inside the dialog, keeps it open, and does not leave the page", async () => {
        const { ApiClientError } = await import("@/lib/api-error");
        Object.assign(mocks.detail, { data: draft() });
        mocks.remove.mockRejectedValue(new ApiClientError(409, "x", { code: "ALREADY_SUBMITTED" }));
        renderDetail(AUTHOR_KEYS, AUTHOR.id);
        fireEvent.pointerDown(screen.getByRole("button", { name: "Lainnya" }), { button: 0, ctrlKey: false });
        fireEvent.click(await screen.findByText("Hapus Draf"));
        const dialog = await screen.findByRole("dialog");
        fireEvent.click(within(dialog).getByRole("button", { name: "Hapus Draf" }));
        expect(await within(dialog).findByText("Versi sudah pernah diajukan, jadi tidak bisa dihapus.")).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });
});
