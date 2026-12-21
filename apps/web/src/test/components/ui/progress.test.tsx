/** @vitest-environment jsdom */
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Progress } from "@/components/ui/progress";

describe("Progress", () => {
  it("exposes the value as aria-valuenow on the progressbar role", () => {
    render(<Progress value={40} aria-label="Progres uji" />);

    const bar = screen.getByRole("progressbar", { name: "Progres uji" });
    expect(bar.getAttribute("aria-valuenow")).toBe("40");
  });
});
