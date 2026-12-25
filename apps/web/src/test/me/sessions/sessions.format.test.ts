// T12 (session persistence): the pure text and order rules of the card "Perangkat Aktif" (ui.md → Rules, SP-AC13, SP-AC15).
import { describe, expect, it } from "vitest";
import {
  devicesHeaderText,
  endsOnText,
  endsOnLongText,
  lastUsedText,
  needsStepUp,
  orderSessions,
} from "@/features/me/sessions/sessions.format";

const NOW = new Date("2026-12-23T12:00:00.000Z");
const ago = (ms: number) => new Date(NOW.getTime() - ms).toISOString();
const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

describe("needsStepUp (SP-BR9, SP-AC15)", () => {
  it("is true when the window was never opened", () => {
    expect(needsStepUp(null, NOW)).toBe(true);
  });

  it("is true when the window has passed", () => {
    expect(needsStepUp(ago(1), NOW)).toBe(true);
    expect(needsStepUp(ago(MIN), NOW)).toBe(true);
  });

  // SP-AC15: a password entry at 10:00:00 still counts at 10:05:00, so the exact end is valid and one ms later is not.
  it("is false at the exact end and true one millisecond after it", () => {
    expect(needsStepUp(NOW.toISOString(), NOW)).toBe(false);
    expect(needsStepUp(NOW.toISOString(), new Date(NOW.getTime() + 1))).toBe(true);
    expect(needsStepUp(new Date(NOW.getTime() + 1).toISOString(), NOW)).toBe(false);
    expect(needsStepUp(new Date(NOW.getTime() + 4 * MIN).toISOString(), NOW)).toBe(false);
  });

  it("is true for a value that is not a date (fail closed: ask for the password)", () => {
    expect(needsStepUp("not a date", NOW)).toBe(true);
  });
});

describe("lastUsedText (DS-T03)", () => {
  it("says baru saja under one minute", () => {
    expect(lastUsedText(ago(30_000), NOW)).toBe("baru saja");
  });

  it("uses minutes, hours, and days", () => {
    expect(lastUsedText(ago(2 * MIN), NOW)).toBe("2 menit lalu");
    expect(lastUsedText(ago(3 * HOUR), NOW)).toBe("3 jam lalu");
    expect(lastUsedText(ago(3 * DAY), NOW)).toBe("3 hari lalu");
    expect(lastUsedText(ago(7 * DAY), NOW)).toBe("7 hari lalu");
  });

  it("shows the absolute date for a value older than 7 days", () => {
    expect(lastUsedText(ago(7 * DAY + 1 * HOUR), NOW)).toBe("16 Des 2026");
  });

  it("treats a time in the future (clock skew) as baru saja", () => {
    expect(lastUsedText(new Date(NOW.getTime() + 5 * MIN).toISOString(), NOW)).toBe("baru saja");
  });
});

describe("end of the session", () => {
  it("formats the visible short date and the accessible long date", () => {
    expect(endsOnText("2027-03-23T12:00:00.000Z")).toBe("23 Mar 2027");
    expect(endsOnLongText("2027-03-23T12:00:00.000Z")).toBe("23 Maret 2027");
  });
});

describe("devicesHeaderText", () => {
  it("counts the devices", () => {
    expect(devicesHeaderText(3)).toBe("3 perangkat masuk");
    expect(devicesHeaderText(1)).toBe("1 perangkat masuk");
  });
});

describe("orderSessions (SP-AC13)", () => {
  const row = (id: string, last: number, current = false) => ({
    id,
    device_label: id,
    ip: null,
    last_ip: null,
    started_at: ago(10 * DAY),
    last_seen_at: ago(last),
    expires_at: "2027-03-23T12:00:00.000Z",
    current,
  });

  it("puts the current session first and the others by last use, newest first", () => {
    const items = [row("old", 6 * DAY), row("me", 5 * MIN, true), row("new", MIN)];
    expect(orderSessions(items).map((s) => s.id)).toEqual(["me", "new", "old"]);
  });

  it("does not change the input array", () => {
    const items = [row("b", DAY), row("a", MIN, true)];
    orderSessions(items);
    expect(items.map((s) => s.id)).toEqual(["b", "a"]);
  });

  it("keeps the API order for equal last use", () => {
    const items = [row("x", DAY), row("y", DAY)];
    expect(orderSessions(items).map((s) => s.id)).toEqual(["x", "y"]);
  });
});
