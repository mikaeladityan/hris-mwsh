/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { formatWib } from "@/lib/utils";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponseSettingsChangeDetailDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { CHECKER_ID, MAKER_ID, changeDetail, userWith } from "./approval-fixtures";

const hooks = vi.hoisted(() => ({
    detail: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    navigate: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => hooks.navigate,
    Link: ({ children, to, params: _params, search: _search, ...rest }: { children: React.ReactNode; to: string; params?: unknown; search?: unknown }) => (
        <a href={to} {...rest}>
            {children}
        </a>
    ),
}));
// The read is a fake; the decision hooks are the real ones (nothing is sent in this suite).
vi.mock("@/features/settings/approval/use.approval", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/approval/use.approval")>()),
    useApprovalDetail: () => hooks.detail,
}));

import { ApprovalDetail } from "@/features/settings/approval/components/approval-detail";

const CHECKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.approve];

function renderDetail(data: ResponseSettingsChangeDetailDTO, actorId = CHECKER_ID) {
    hooks.detail.data = data;
    const store = createStore();
    store.set(currentUserAtom, userWith(CHECKER, actorId));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <ApprovalDetail changeId={data.id} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    hooks.detail.data = undefined;
    hooks.detail.isLoading = false;
    hooks.detail.isError = false;
});
afterEach(() => vi.clearAllMocks());

describe("approval detail (object page with a decision footer)", () => {
    it("shows the header, the key facts, old and new value, reason, impact, and the steps", () => {
        renderDetail(changeDetail());

        expect(screen.getByRole("heading", { name: /Perubahan test\.rate/ })).toBeTruthy();
        expect(screen.getByText("Menunggu (Langkah 1 dari 2)")).toBeTruthy();
        expect(screen.getByRole("link", { name: /Persetujuan/ }).getAttribute("href")).toBe("/system-settings/approvals");
        expect(screen.getByText("Perusahaan · Perusahaan A")).toBeTruthy();
        expect(screen.getByText("Maker Satu")).toBeTruthy();
        expect(screen.getByText("Menyesuaikan tarif")).toBeTruthy();
        expect(screen.getByLabelText("Nilai Lama").textContent).toBe("5");
        expect(screen.getByLabelText("Nilai Baru").textContent).toBe("8");
        expect(screen.getByText("12 akun")).toBeTruthy();
        const steps = screen.getByRole("table", { name: "Langkah Persetujuan" });
        expect(within(steps).getAllByRole("row")).toHaveLength(3);
    });

    it("shows the action of the change and the decision time of a step (ui.md Elements, review E1)", () => {
        const base = changeDetail();
        const decidedAt = "2026-12-22T03:00:00.000Z";
        renderDetail(
            changeDetail({
                action: "correct",
                steps: [{ ...base.steps[0]!, status: "approved", decided_by: { id: "u2", name: "Checker Satu" }, decided_at: decidedAt }, base.steps[1]!],
            }),
        );

        expect(screen.getByText("Aksi")).toBeTruthy();
        expect(screen.getByText("Koreksi")).toBeTruthy();
        const steps = screen.getByRole("table", { name: "Langkah Persetujuan" });
        expect(within(steps).getByRole("columnheader", { name: "Diputuskan" })).toBeTruthy();
        expect(within(steps).getByText(formatWib(decidedAt))).toBeTruthy();
    });

    it("shows the decision pair in the footer only when can_decide is true", () => {
        renderDetail(changeDetail({ can_decide: true }));

        expect(screen.getByRole("button", { name: "Setujui" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Tolak" })).toBeTruthy();
    });

    it("hides the decision pair when can_decide is false", () => {
        renderDetail(changeDetail({ can_decide: false }));

        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
    });

    it("shows the maker alert and no decision pair to the maker of a pending change (AC21)", () => {
        renderDetail(changeDetail({ can_decide: false }), MAKER_ID);

        expect(screen.getByText("Anda yang mengajukan perubahan ini")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
    });

    it("shows no maker alert to another account", () => {
        renderDetail(changeDetail());

        expect(screen.queryByText("Anda yang mengajukan perubahan ini")).toBeNull();
    });

    it("shows no maker alert once the change is decided", () => {
        renderDetail(changeDetail({ status: "approved", can_decide: false }), MAKER_ID);

        expect(screen.queryByText("Anda yang mengajukan perubahan ini")).toBeNull();
    });

    it("shows the expired alert (AC25)", () => {
        renderDetail(changeDetail({ status: "expired", can_decide: false, decided_at: "2027-02-02T01:00:00.000Z" }));

        expect(screen.getByText("Perubahan kedaluwarsa")).toBeTruthy();
    });

    it("renders template text as plain text, never as HTML (AB10)", () => {
        renderDetail(
            changeDetail({
                target_type: "template",
                old_value: null,
                new_value: { title: "Judul", body: "<img src=x onerror=alert(1)> <b>tebal</b>" },
            }),
        );

        const newValue = screen.getByLabelText("Nilai Baru");
        expect(newValue.textContent).toContain("<b>tebal</b>");
        expect(newValue.querySelector("b")).toBeNull();
        expect(newValue.querySelector("img")).toBeNull();
    });

    it("opens the approve dialog and the reject dialog", () => {
        renderDetail(changeDetail());

        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        expect(screen.getByRole("dialog", { name: "Setujui perubahan?" })).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    });

    it("opens the reject dialog from Tolak", () => {
        renderDetail(changeDetail());

        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));
        expect(screen.getByRole("dialog", { name: "Tolak perubahan?" })).toBeTruthy();
    });

    it("shows the error state with Coba Lagi", () => {
        hooks.detail.isError = true;
        render(
            <JotaiProvider store={createStore()}>
                <ApprovalDetail changeId="x" />
            </JotaiProvider>,
        );

        expect(screen.getByText("Perubahan gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(hooks.detail.refetch).toHaveBeenCalled();
    });
});
