/** @vitest-environment jsdom */
// BR9 (permohonan ui.md → Create, resubmit): `?ulang=<id>` reads the rejected request first. A reload failure is not an answer about
// eligibility; only a response that says `can_resubmit` is false (or a 404) gives the final message.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const mocks = vi.hoisted(() => ({
    previous: { data: undefined as unknown, error: null as unknown, isLoading: false, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/features/permohonan/use.permohonan", () => ({ useMyPermohonanRequest: () => mocks.previous }));
vi.mock("@/features/permohonan/components/permohonan-create-form", () => ({
    PermohonanCreateForm: ({ previousRequest }: { previousRequest: { id: string } | null }) => createElement("div", null, `FORM ${previousRequest?.id ?? "baru"}`),
}));

import { PermohonanCreatePage } from "@/features/permohonan/components/permohonan-create-page";

const ID = "11111111-1111-4111-8111-111111111111";

beforeEach(() => {
    Object.assign(mocks.previous, { data: undefined, error: null, isLoading: false, isError: false });
    mocks.previous.refetch.mockReset();
});
afterEach(() => cleanup());

describe("PermohonanCreatePage", () => {
    it("opens the empty form without `ulang`", () => {
        render(<PermohonanCreatePage ulang={undefined} />);
        expect(screen.getByText("FORM baru")).toBeTruthy();
    });

    it("starts from the rejected request that can be resubmitted", () => {
        mocks.previous.data = { id: ID, can_resubmit: true };
        render(<PermohonanCreatePage ulang={ID} />);
        expect(screen.getByText(`FORM ${ID}`)).toBeTruthy();
    });

    it("shows the eligibility message only when the response says `can_resubmit` is false, or for a 404", () => {
        mocks.previous.data = { id: ID, can_resubmit: false };
        const { unmount } = render(<PermohonanCreatePage ulang={ID} />);
        expect(screen.getByText("Permohonan ini tidak dapat diajukan ulang.")).toBeTruthy();
        unmount();
        Object.assign(mocks.previous, { data: undefined, isError: true, error: new ApiClientError(404, "tidak ada", {}) });
        render(<PermohonanCreatePage ulang={ID} />);
        expect(screen.getByText("Permohonan ini tidak dapat diajukan ulang.")).toBeTruthy();
    });

    it("offers a reload, not the eligibility message, for a network failure or a 500 (tofe-r1-s23-F3)", () => {
        Object.assign(mocks.previous, { data: undefined, isError: true, error: new ApiClientError(500, "gagal", {}) });
        render(<PermohonanCreatePage ulang={ID} />);
        expect(screen.queryByText("Permohonan ini tidak dapat diajukan ulang.")).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: /Coba Lagi|Muat Ulang/ }));
        expect(mocks.previous.refetch).toHaveBeenCalledTimes(1);
    });
});
