// @vitest-environment jsdom
// T45, AC54 (BR29): the home card "Pengumuman Wajib Dibaca" in the card slot of /me/home.
import { cleanup, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { EmployeeCardSlot } from "@/components/employee-shell/card-slot";
import { RequiredCard } from "@/features/me/announcement/components/required-card";
import type { ResponseOwnAnnouncementItemDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({ result: {} as Record<string, unknown> }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children, className }: { to: string; params?: Record<string, string>; children: ReactNode; className?: string }) => (
        <a href={params ? to.replace("$id", params.id ?? "") : to} className={className}>
            {children}
        </a>
    ),
}));
vi.mock("@/features/me/announcement/use.announcement", () => ({
    useRequiredAnnouncements: () => state.result,
}));

const row = (n: number, over: Partial<ResponseOwnAnnouncementItemDTO> = {}): ResponseOwnAnnouncementItemDTO => ({
    id: `a-${n}`,
    version_id: `v-${n}`,
    version_number: 1,
    title: `Wajib ${n}`,
    status: "PUBLISHED",
    published_at: "2027-03-01T03:00:00.000Z",
    ack_required: true,
    due_date: "2027-03-20",
    pending: true,
    overdue: false,
    acknowledged_at: null,
    ...over,
});

const rows = (count: number) => Array.from({ length: count }, (_, i) => row(i + 1));
const answer = (items: ResponseOwnAnnouncementItemDTO[], next_cursor: string | null) => ({
    data: { items, next_cursor },
    isLoading: false,
    isError: false,
});

beforeEach(() => {
    state.result = answer(rows(3), null);
});
afterEach(cleanup);

describe("AC54: the rows and the title badge", () => {
    it("lists 5 rows and the badge '5+' when the fetch returns 5 rows and a next_cursor (at least 6 pending)", () => {
        state.result = answer(rows(5), "cursor-6");
        render(<RequiredCard />);
        expect(screen.getAllByRole("listitem")).toHaveLength(5);
        expect(screen.getByTestId("required-card-badge").textContent).toBe("5+");
    });

    it("shows the badge '3' for 3 pending rows (no next_cursor)", () => {
        render(<RequiredCard />);
        expect(screen.getAllByRole("listitem")).toHaveLength(3);
        expect(screen.getByTestId("required-card-badge").textContent).toBe("3");
    });

    it("shows the badge '5', not '5+', for exactly 5 pending rows (no next_cursor)", () => {
        state.result = answer(rows(5), null);
        render(<RequiredCard />);
        expect(screen.getByTestId("required-card-badge").textContent).toBe("5");
    });

    it("shows title, due date, and the badge 'Lewat Tenggat' only for an overdue row", () => {
        state.result = answer([row(1, { overdue: true }), row(2, { due_date: null })], null);
        render(<RequiredCard />);
        const [first, second] = screen.getAllByRole("listitem");
        expect(within(first!).getByText("Wajib 1")).toBeTruthy();
        expect(within(first!).getByText("Tenggat 20/03/2027")).toBeTruthy();
        expect(within(first!).getByText("Lewat Tenggat")).toBeTruthy();
        expect(within(second!).queryByText("Lewat Tenggat")).toBeNull();
        expect(within(second!).queryByText(/Tenggat/)).toBeNull();
    });

    it("links each row to its page and 'Lihat semua' to the list", () => {
        render(<RequiredCard />);
        expect(screen.getByRole("link", { name: /Wajib 2/ }).getAttribute("href")).toBe("/me/announcements/a-2");
        expect(screen.getByRole("link", { name: "Lihat semua" }).getAttribute("href")).toBe("/me/announcements");
    });

    it("lets the header and the title group wrap, so a wide title never covers 'Lihat semua' at 360 px and 200% text", () => {
        state.result = answer(rows(5), "cursor-6");
        render(<RequiredCard />);
        const title = screen.getByRole("heading", { name: "Pengumuman Wajib Dibaca" });
        const titleGroup = title.parentElement!;
        const header = titleGroup.parentElement!;
        expect(titleGroup.classList.contains("flex-wrap")).toBe(true);
        expect(header.classList.contains("flex-wrap")).toBe(true);
        expect(within(header).getByRole("link", { name: "Lihat semua" }).classList.contains("shrink-0")).toBe(true);
    });

    it("shows no body text, and no cursor in any link", () => {
        state.result = answer(rows(5), "secret-cursor");
        const { container } = render(<RequiredCard />);
        expect(container.textContent).not.toContain("secret-cursor");
        for (const link of screen.getAllByRole("link")) expect(link.getAttribute("href")).not.toContain("cursor");
    });
});

describe("AC58: the card always shows", () => {
    it("shows a placeholder and 'Lihat semua', with no badge and no row, when nothing is pending", () => {
        state.result = answer([], null);
        render(<RequiredCard />);
        const card = within(screen.getByRole("region", { name: "Pengumuman" }));
        expect(card.getByText("Tidak ada pengumuman yang perlu dikonfirmasi.")).toBeTruthy();
        expect(card.getByRole("link", { name: "Lihat semua" }).getAttribute("href")).toBe("/me/announcements");
        expect(card.queryByTestId("required-card-badge")).toBeNull();
        expect(card.queryAllByRole("listitem")).toHaveLength(0);
    });

    it("says that the read failed, and never that nothing is pending", () => {
        state.result = { data: undefined, isLoading: false, isError: true };
        render(<RequiredCard />);
        expect(screen.getByText("Pengumuman gagal dimuat.")).toBeTruthy();
        expect(screen.queryByText("Tidak ada pengumuman yang perlu dikonfirmasi.")).toBeNull();
        expect(screen.queryByRole("alert")).toBeNull();
    });

    it("shows a skeleton while it loads", () => {
        state.result = { data: undefined, isLoading: true, isError: false };
        render(<RequiredCard />);
        expect(screen.getByTestId("required-card-skeleton")).toBeTruthy();
    });

    it("fills the slot of Beranda when nothing is pending", () => {
        state.result = answer([], null);
        render(
            <EmployeeCardSlot>
                <RequiredCard />
            </EmployeeCardSlot>,
        );
        expect(screen.getByTestId("employee-card-slot").childElementCount).toBe(1);
    });
});
