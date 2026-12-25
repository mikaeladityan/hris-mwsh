// @vitest-environment jsdom
// T40, P-AC40 (BR31): the banner in the banner slot of the employee shell follows `compliant`.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { EmployeeShell } from "@/components/employee-shell/employee-shell";
import { EmployeeNoticeBanner } from "@/features/privacy-notice/components/employee-notice-banner";

const state = vi.hoisted(() => ({ mine: {} as Record<string, unknown>, pathname: "/me/schedule" }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children, className }: { to: string; children: ReactNode; className?: string }) => (
        <a href={to} className={className}>
            {children}
        </a>
    ),
    useRouterState: ({ select }: { select: (s: { location: { pathname: string } }) => unknown }) =>
        select({ location: { pathname: state.pathname } }),
    useRouter: () => ({}),
    useCanGoBack: () => false,
}));
vi.mock("@/features/privacy-notice/use.privacy-notice", () => ({ useMePrivacyNotice: () => state.mine }));
vi.mock("@/components/providers/page-title", () => ({ useCurrentPageTitle: () => "Jadwal Saya" }));

const answer = (over: Record<string, unknown> = {}) => ({
    data: { applicable: true, required: true, compliant: false, required_version_id: "v", version: null, acknowledged_at: null, ...over },
});

beforeEach(() => {
    state.mine = answer();
    state.pathname = "/me/schedule";
});
afterEach(cleanup);

describe("P-AC40: the banner follows compliant", () => {
    it("shows the text and the link 'Baca Sekarang' when required is true and compliant is false", () => {
        render(<EmployeeNoticeBanner />);
        expect(screen.getByText("Ada pemberitahuan privasi baru yang perlu Anda baca.")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Baca Sekarang" }).getAttribute("href")).toBe("/me/privacy-notice");
    });

    it("AC166: 'Tutup' hides the alert on every page until the app loads again", () => {
        const { rerender, unmount } = render(<EmployeeNoticeBanner />);
        fireEvent.click(screen.getByRole("button", { name: "Tutup" }));
        expect(screen.queryByRole("alert")).toBeNull();
        state.pathname = "/me/home";
        rerender(<EmployeeNoticeBanner />);
        expect(screen.queryByRole("alert")).toBeNull();
        unmount();
        render(<EmployeeNoticeBanner />);
        expect(screen.getByRole("alert")).toBeTruthy();
    });

    describe("with an exit animation", () => {
        // jsdom has no AnimationEvent: a plain event carries the animation name, as the browser event does.
        const send = (target: HTMLElement, type: "animationend" | "animationcancel", animationName: string) =>
            fireEvent(target, Object.assign(new Event(type, { bubbles: true }), { animationName }));
        let spy: ReturnType<typeof vi.spyOn>;
        beforeEach(() => {
            const real = window.getComputedStyle.bind(window);
            spy = vi.spyOn(window, "getComputedStyle").mockImplementation((element, pseudo) => {
                const style = real(element, pseudo);
                Object.defineProperty(style, "animationName", { configurable: true, value: "shell-alert-out" });
                return style;
            });
        });
        afterEach(() => spy.mockRestore());

        it("AC167: 'Tutup' waits for the exit animation, and then removes the alert", () => {
            render(<EmployeeNoticeBanner />);
            const alert = screen.getByTestId("privacy-notice-banner");
            fireEvent.click(within(alert).getByLabelText("Tutup"));
            expect(alert.getAttribute("data-state")).toBe("closed");
            expect(alert.isConnected).toBe(true);
            send(alert, "animationend", "shell-alert-out");
            expect(alert.isConnected).toBe(false);
        });

        // pr129d-r1-s1-F1: reduced motion switched on, or the alert hidden, cancels the animation: no end event comes.
        it("AC167: a cancelled exit animation also removes the alert", () => {
            render(<EmployeeNoticeBanner />);
            const alert = screen.getByTestId("privacy-notice-banner");
            fireEvent.click(within(alert).getByLabelText("Tutup"));
            expect(alert.isConnected).toBe(true);
            send(alert, "animationcancel", "shell-alert-out");
            expect(alert.isConnected).toBe(false);
        });

        // pr129d-r2-s0-F1: a cancelled entry animation is not the end of the exit.
        it("AC167: a cancelled entry animation after 'Tutup' keeps the alert until the exit animation ends", () => {
            render(<EmployeeNoticeBanner />);
            const alert = screen.getByTestId("privacy-notice-banner");
            fireEvent.click(within(alert).getByLabelText("Tutup"));
            send(alert, "animationcancel", "shell-alert-in");
            expect(alert.isConnected).toBe(true);
            send(alert, "animationcancel", "shell-alert-out");
            expect(alert.isConnected).toBe(false);
        });

        // pr129d-r1-s1-F2: the user closed version A, so a version B that arrives during the exit stays visible.
        it("AC166: a newer version that arrives during the exit animation stays visible", () => {
            state.mine = answer({ required_version_id: "A" });
            const { rerender } = render(<EmployeeNoticeBanner />);
            fireEvent.click(screen.getByRole("button", { name: "Tutup" }));
            state.mine = answer({ required_version_id: "B" });
            rerender(<EmployeeNoticeBanner />);
            const alert = screen.getByTestId("privacy-notice-banner");
            send(alert, "animationend", "shell-alert-out");
            expect(screen.getByTestId("privacy-notice-banner").getAttribute("data-state")).toBe("open");
            expect(screen.getByRole("alert")).toBeTruthy();
        });
    });

    it("AC166: a newer required version shows the alert again after a close", () => {
        const { rerender } = render(<EmployeeNoticeBanner />);
        fireEvent.click(screen.getByRole("button", { name: "Tutup" }));
        state.mine = answer({ required_version_id: "v-next" });
        rerender(<EmployeeNoticeBanner />);
        expect(screen.getByRole("alert")).toBeTruthy();
    });

    it.each([
        ["compliant (grace or acknowledged)", { compliant: true }],
        ["nothing required", { required: false, compliant: true }],
        ["no employee", { applicable: false, required: false, compliant: true }],
    ])("shows nothing when %s", (_name, over) => {
        state.mine = answer(over);
        const { container } = render(<EmployeeNoticeBanner />);
        expect(container.firstChild).toBeNull();
    });

    it("shows nothing while the read is pending or failed", () => {
        state.mine = { data: undefined, isLoading: true };
        const { container } = render(<EmployeeNoticeBanner />);
        expect(container.firstChild).toBeNull();
    });

    it("hides on the notice page itself, where the button is", () => {
        state.pathname = "/me/privacy-notice";
        const { container } = render(<EmployeeNoticeBanner />);
        expect(container.firstChild).toBeNull();
    });
});

describe("the banner slot of the shell", () => {
    it("shows the banner above the page content", () => {
        render(
            <EmployeeShell banner={<EmployeeNoticeBanner />} navItems={[]}>
                <p>Isi halaman</p>
            </EmployeeShell>,
        );
        const slot = screen.getByTestId("employee-banner-slot");
        expect(slot.textContent).toContain("Ada pemberitahuan privasi baru");
        expect(slot.compareDocumentPosition(screen.getByRole("main")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });

    it("keeps an empty slot hidden, so a compliant employee sees no empty strip", () => {
        state.mine = answer({ compliant: true });
        render(
            <EmployeeShell banner={<EmployeeNoticeBanner />} navItems={[]}>
                <p>Isi halaman</p>
            </EmployeeShell>,
        );
        const slot = screen.getByTestId("employee-banner-slot");
        expect(slot.childElementCount).toBe(0);
        expect(slot.className).toContain("empty:hidden");
    });
});
