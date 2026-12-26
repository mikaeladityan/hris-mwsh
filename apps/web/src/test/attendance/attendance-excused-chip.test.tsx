/** @vitest-environment jsdom */
// T119: a day that an approved time off covers has the daily status `EXCUSED`, and a punch on it is the anomaly
// `PUNCH_ON_EXCUSED_DAY` (attendance delta, DS-C08). The chip says `Cuti` in the information color; the other statuses keep the
// neutral chip. The anomaly filter keeps the new kind.
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { DailyStatusChip } from "@/features/attendance/components/daily-status-chip";
import { parseAnomaliesSearch } from "@/features/attendance/attendance.search";
import type { AttendanceDailyStatusDTO } from "@/lib/contract-types";

afterEach(cleanup);

describe("AttendanceExcusedChip", () => {
  it("shows `Cuti` in the information color for an excused day", () => {
    render(<DailyStatusChip status="EXCUSED" />);
    const chip = screen.getByText("Cuti");
    expect(chip.className).toContain("text-info");
    expect(chip.className).toContain("bg-info/10");
  });

  it("keeps the neutral chip and the label of every other status", () => {
    const labels: Array<[AttendanceDailyStatusDTO, string]> = [
      ["PLANNED", "Terjadwal"],
      ["COMPLETE", "Lengkap"],
      ["ABSENT", "Tidak Hadir"],
    ];
    for (const [status, label] of labels) {
      render(<DailyStatusChip status={status} />);
      const chip = screen.getByText(label);
      expect(chip.className).toContain("bg-secondary");
      expect(chip.className).toContain("text-secondary-foreground");
      expect(chip.className).not.toMatch(/(^|\s)(text|bg|border)-(info|warning|destructive)/);
      cleanup();
    }
  });
});

describe("PUNCH_ON_EXCUSED_DAY filter", () => {
  it("keeps the kind `PUNCH_ON_EXCUSED_DAY` in the anomaly search of the URL", () => {
    expect(parseAnomaliesSearch({ kind: "PUNCH_ON_EXCUSED_DAY" }).kind).toBe("PUNCH_ON_EXCUSED_DAY");
  });
});
