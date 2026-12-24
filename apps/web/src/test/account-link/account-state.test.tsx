/** @vitest-environment jsdom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { AccountStateBadge, AccountStateLine } from "@/components/account-link";

afterEach(() => cleanup());

describe("AccountStateBadge (AA-AC28)", () => {
  it.each([
    ["NOT_ACTIVATED", "Belum diaktivasi"],
    ["LINK_LIVE", "Tautan berlaku"],
    ["LINK_EXPIRED", "Tautan kedaluwarsa"],
    ["ACTIVATED", "Aktif"],
  ] as const)("shows %s as text without a date", (state, label) => {
    render(<AccountStateBadge state={state} />);
    expect(screen.getByText(label).textContent).toBe(label);
  });
});

describe("AccountStateLine (AA-AC28)", () => {
  it("shows the date of a live link on the detail", () => {
    render(<AccountStateLine activated_at={null} link_state="LIVE" link_expires_at="2026-12-31T03:00:00Z" />);
    expect(screen.getByText("Tautan berlaku sampai 31 Desember 2026")).toBeTruthy();
  });

  it("shows two lines for an activated account with a live reset link", () => {
    render(<AccountStateLine activated_at="2026-12-20T03:00:00Z" link_state="LIVE" link_expires_at="2026-12-24T04:00:00Z" />);
    expect(screen.getByText("Aktif sejak 20 Desember 2026")).toBeTruthy();
    expect(screen.getByText("Tautan berlaku sampai 24 Desember 2026")).toBeTruthy();
  });

  it("shows 'Belum diaktivasi' for an account with no link", () => {
    render(<AccountStateLine activated_at={null} link_state="NONE" />);
    expect(screen.getByText("Belum diaktivasi")).toBeTruthy();
  });
});
