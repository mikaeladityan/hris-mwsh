/** @vitest-environment jsdom */
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({
    session: null as unknown,
    end: vi.fn(),
    lifecycle: vi.fn(),
}));

vi.mock("@/features/me/act-as/use.act-as-session", () => ({
    useActAsSession: () => ({ session: state.session, isActAs: state.session !== null, end: state.end }),
    useActAsLifecycle: state.lifecycle,
}));

import { ActAsBanner } from "@/features/me/act-as/components/act-as-banner";

const SESSION = {
    target: { id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11", email: "sari@example.test", name: "Sari Dewi" },
    started_at: new Date("2026-11-17T09:00:00.000Z"),
    expires_at: new Date("2026-11-17T10:00:00.000Z"),
};

beforeEach(() => {
    state.session = null;
    state.end.mockResolvedValue(undefined);
});

afterEach(() => vi.clearAllMocks());

describe("ActAsBanner", () => {
    it("renders nothing in the own session, and still mounts the session lifecycle", () => {
        const { container } = render(<ActAsBanner />);

        expect(container.textContent).toBe("");
        expect(state.lifecycle).toHaveBeenCalledTimes(1);
    });

    it("shows the target and the end time (AC20)", () => {
        state.session = SESSION;

        render(<ActAsBanner />);

        const banner = screen.getByRole("alert");
        expect(banner.textContent).toContain("Anda bekerja sebagai Sari Dewi (sari@example.test)");
        expect(banner.textContent).toContain("berakhir 17.00 WIB");
    });

    it("ends the session with Kembali ke akun saya (AC23)", async () => {
        state.session = SESSION;

        render(<ActAsBanner />);
        fireEvent.click(screen.getByRole("button", { name: "Kembali ke akun saya" }));

        await waitFor(() => expect(state.end).toHaveBeenCalledTimes(1));
    });

    it("has no close control: the banner stays during act-as", () => {
        state.session = SESSION;

        render(<ActAsBanner />);

        expect(screen.getAllByRole("button")).toHaveLength(1);
    });
});
