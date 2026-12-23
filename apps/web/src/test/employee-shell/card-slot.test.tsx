/** @vitest-environment jsdom */
// T36 (ui.md → Employee shell): the card slot above the day cards of Jadwal Saya.
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { CARD_SLOT_MAX_ROWS, EmployeeCardSlot } from "@/components/employee-shell/card-slot";

afterEach(cleanup);

describe("EmployeeCardSlot", () => {
    it("renders nothing while it has no row, so it takes no space", () => {
        const { container } = render(<EmployeeCardSlot />);
        expect(container.firstChild).toBeNull();
        render(<EmployeeCardSlot>{null}</EmployeeCardSlot>);
        expect(screen.queryByTestId("employee-card-slot")).toBeNull();
    });

    it("renders each row that another module gives", () => {
        render(
            <EmployeeCardSlot>
                <p>Pengumuman A</p>
                <p>Pengumuman B</p>
            </EmployeeCardSlot>,
        );
        expect(screen.getByTestId("employee-card-slot").children).toHaveLength(2);
    });

    it("renders at most five rows", () => {
        expect(CARD_SLOT_MAX_ROWS).toBe(5);
        render(
            <EmployeeCardSlot>
                {Array.from({ length: 8 }, (_, index) => (
                    <p key={index}>Baris {index + 1}</p>
                ))}
            </EmployeeCardSlot>,
        );
        expect(screen.getByTestId("employee-card-slot").children).toHaveLength(5);
        expect(screen.queryByText("Baris 6")).toBeNull();
    });
});
