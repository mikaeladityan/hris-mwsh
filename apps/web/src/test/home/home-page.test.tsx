/** @vitest-environment jsdom */
// BR64, AC154, AC157 to AC160: the page Beranda (`/me/home`) of the employee shell.
import { isRedirect } from "@tanstack/react-router";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AttendanceNextActionReasonDTO, ResponseAttendanceTodayDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({
  today: {} as Record<string, unknown>,
  required: {} as Record<string, unknown>,
  notice: {} as Record<string, unknown>,
  install: "manual",
  readPosition: vi.fn(),
  openCamera: vi.fn(),
}));
vi.mock("@/features/attendance/use.attendance", () => ({ useAttendanceToday: () => state.today }));
vi.mock("@/features/me/announcement/use.announcement", () => ({ useRequiredAnnouncements: () => state.required }));
vi.mock("@/features/privacy-notice/use.privacy-notice", () => ({ useMePrivacyNotice: () => state.notice }));
vi.mock("@/components/employee-shell/use-pwa-install", () => ({ usePwaInstall: () => ({ mode: state.install, install: vi.fn(), close: vi.fn() }) }));
vi.mock("@/features/attendance/geolocation", () => ({ readPosition: state.readPosition }));
vi.mock("@/features/attendance/camera", () => ({ openCamera: state.openCamera }));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({ to, hash, children, params: _params, search: _search, ...rest }: { to: string; hash?: string; children: ReactNode; params?: object; search?: object }) => (
    <a href={hash ? `${to}#${hash}` : to} {...rest}>
      {children}
    </a>
  ),
}));

import { Route } from "@/app/(employee)/me/home";
import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";
import { HomePage } from "@/features/home/components/home-page";
import { announcementOf, noticeOf, splitPeriods, todayOf } from "./home.fixtures";

const userOf = (over: Partial<AuthUser> = {}): AuthUser => ({
  id: "u1",
  email: "u1@example.com",
  status: "ACTIVE",
  role: "staff",
  position: { name: "Staf Gudang", slug: "staf-gudang" },
  permissions: [],
  profile: { first_name: "Ratna", last_name: "Wulandari", photo: null },
  employee_id: "0198f0c2-7a1e-7c3b-9d1e-2f6a8b4c5d70",
  ...over,
});

function show(today?: ResponseAttendanceTodayDTO, user: AuthUser = userOf()) {
  if (today) state.today = { data: today, isLoading: false, isError: false, refetch: vi.fn() };
  const store = createStore();
  store.set(currentUserAtom, user);
  return render(
    <Provider store={store}>
      <HomePage />
    </Provider>,
  );
}
const card = () => within(screen.getByRole("region", { name: "Jadwal Hari Ini" }));
/** Any element with the text of the action: a disabled button is not allowed either (AC158). */
const punchText = () => screen.queryByText(/^Absen (Masuk|Pulang)$/);
const punchLink = () => screen.queryByRole("link", { name: /^Absen (Masuk|Pulang)$/ });

beforeEach(() => {
  state.today = { data: todayOf(), isLoading: false, isError: false, refetch: vi.fn() };
  state.required = { data: { items: [announcementOf()], next_cursor: null }, isLoading: false, isError: false };
  state.notice = { data: noticeOf(), isPending: false };
  state.install = "manual";
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("AC157: who, when, where, and one action", () => {
  it("shows the name, the position, the date, the hours, the work mode, the location, and the punch link", () => {
    show();
    expect(screen.getByRole("heading", { name: "Ratna Wulandari" })).toBeTruthy();
    expect(screen.getByText("Staf Gudang")).toBeTruthy();
    expect(card().getByText("Selasa 5 Jan 2027")).toBeTruthy();
    expect(card().getByTestId("home-hours").textContent).toContain("09:00 - 17:30");
    expect(card().getByText("WFO")).toBeTruthy();
    expect(card().getByText("Office 1")).toBeTruthy();
    expect(card().getByTestId("shift-bar")).toBeTruthy();
    expect(punchLink()?.getAttribute("href")).toBe("/me/attendance");
  });

  it.each([
    ["CLOCK_IN", "Absen Masuk"],
    ["CLOCK_OUT", "Absen Pulang"],
  ] as const)("names %s as %s, links to Absensi, and starts no camera or location request", (kind, label) => {
    show(todayOf({ next_action: { kind, occurrence_no: 1, reason: null } }));
    expect(punchLink()?.textContent).toBe(label);
    expect(punchLink()?.getAttribute("href")).toBe("/me/attendance");
    fireEvent.click(punchLink()!);
    expect(state.readPosition).not.toHaveBeenCalled();
    expect(state.openCamera).not.toHaveBeenCalled();
  });

  it("shows the first start, the last end, and the number of periods of a split day", () => {
    show(todayOf({ periods: splitPeriods("DONE", "NEXT"), next_action: { kind: "CLOCK_IN", occurrence_no: 2, reason: null } }));
    expect(card().getByTestId("home-hours").textContent).toContain("07:00 - 21:00");
    expect(card().getByText("2 periode")).toBeTruthy();
    expect(card().getAllByTestId("shift-bar")).toHaveLength(1);
    expect(card().getByTestId("home-bar-times").textContent).toBe("17:0021:00");
  });

  it("shows the area of a WFA day, and only the name without a position", () => {
    show(todayOf({ work_mode: "WFA", wfa_area_name: "Dekat Office 1" }), userOf({ position: undefined }));
    expect(card().getByText("Dekat Office 1")).toBeTruthy();
    expect(screen.queryByTestId("home-position")).toBeNull();
  });
});

describe("AC158: a day without an action shows one reason and no button", () => {
  const REASONS: [AttendanceNextActionReasonDTO, RegExp][] = [
    ["NO_PLANNED_WORK", /Belum ada jadwal/],
    ["DAY_OFF", /Hari ini libur/],
    ["OUTSIDE_EMPLOYMENT", /tidak lagi aktif/],
    ["NO_GEOFENCE", /Titik absen belum diatur/],
    ["WINDOW_NOT_OPEN", /dibuka pukul 08:00/],
    ["PRIVACY_NOT_ACKNOWLEDGED", /pemberitahuan privasi/],
    ["DAY_COMPLETE", /sudah lengkap/],
    ["RECORD_CLOSED", /sudah ditutup/],
  ];
  it.each(REASONS)("%s, with and without an action kind", (reason, text) => {
    for (const kind of ["NONE", "CLOCK_IN", "CLOCK_OUT"] as const) {
      show(todayOf({ next_action: { kind, reason, opens_at: "2027-01-05T01:00:00Z" } }));
      expect(card().getByText(text)).toBeTruthy();
      expect(punchText()).toBeNull();
      cleanup();
    }
  });

  it("hides the action while the notice is not acknowledged, also when the server names a kind", () => {
    show(todayOf({ privacy_acknowledged: false }));
    expect(card().getByText(/pemberitahuan privasi/)).toBeTruthy();
    expect(punchText()).toBeNull();
  });

  it("shows the date and the reason, and no hours or bar, for a day without a period", () => {
    show(todayOf({ periods: [], work_mode: null, location_name: null, next_action: { kind: "NONE", reason: "DAY_OFF" } }));
    expect(card().getByText("Selasa 5 Jan 2027")).toBeTruthy();
    expect(card().getByText(/Hari ini libur/)).toBeTruthy();
    expect(card().queryByTestId("home-hours")).toBeNull();
    expect(card().queryByTestId("shift-bar")).toBeNull();
  });
});

describe("AC159: each part loads and fails alone", () => {
  it("a failed read of today shows its error and Muat Ulang; the rest stays", () => {
    const refetch = vi.fn();
    state.today = { data: undefined, isLoading: false, isError: true, refetch };
    show();
    expect(card().getByText("Absensi gagal dimuat.")).toBeTruthy();
    fireEvent.click(card().getByRole("button", { name: "Muat Ulang" }));
    expect(refetch).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("heading", { name: "Ratna Wulandari" })).toBeTruthy();
    expect(screen.getByRole("navigation", { name: "Pintasan" })).toBeTruthy();
    expect(screen.getByText("Aturan jam masuk gudang")).toBeTruthy();
  });

  it("a pending read of today shows a skeleton in its card only", () => {
    state.today = { data: undefined, isLoading: true, isError: false, refetch: vi.fn() };
    show();
    expect(card().getByTestId("home-today-skeleton")).toBeTruthy();
    expect(screen.getByText("Aturan jam masuk gudang")).toBeTruthy();
  });

  it("no pending announcement leaves the card with its placeholder (announcement AC58)", () => {
    state.required = { data: { items: [], next_cursor: null }, isLoading: false, isError: false };
    show();
    expect(screen.queryByText("Pengumuman Wajib Dibaca")).toBeNull();
    expect(screen.getByText("Tidak ada pengumuman yang perlu dikonfirmasi.")).toBeTruthy();
  });
});

describe("AC160: the shortcuts and the route", () => {
  it("opens the four targets", () => {
    show();
    const links = within(screen.getByRole("navigation", { name: "Pintasan" })).getAllByRole("link");
    expect(links.map((link) => [link.textContent, link.getAttribute("href")])).toEqual([
      ["Riwayat Absensi", "/me/attendance/history"],
      ["Alamat", "/me/address"],
      ["Tanda Tangan", "/me/signature"],
      ["Privasi", "/me/privacy-notice"],
    ]);
  });

  it("sends an account without an employee_id to /account and keeps the others", () => {
    const targetOf = (user: AuthUser) => {
      const store = createStore();
      store.set(currentUserAtom, user);
      const { beforeLoad } = Route.options as unknown as { beforeLoad: (args: { context: { store: typeof store } }) => void };
      try {
        beforeLoad({ context: { store } });
        return null;
      } catch (error) {
        if (!isRedirect(error)) throw error;
        return String((error.options as { to?: string }).to);
      }
    };
    expect(targetOf(userOf({ employee_id: null }))).toBe("/account");
    expect(targetOf(userOf())).toBeNull();
  });
});

describe("AC154: one strip for each page", () => {
  it("shows the install card, and hides it while the privacy notice banner shows", () => {
    show();
    expect(screen.getByTestId("install-card")).toBeTruthy();
    cleanup();
    state.notice = { data: noticeOf({ compliant: false }), isPending: false };
    show();
    expect(screen.queryByTestId("install-card")).toBeNull();
  });

  it("waits for the notice before the install card shows, and shows it when that read fails", () => {
    state.notice = { data: undefined, isPending: true };
    show();
    expect(screen.queryByTestId("install-card")).toBeNull();
    cleanup();
    state.notice = { data: undefined, isPending: false, isError: true };
    show();
    expect(screen.getByTestId("install-card")).toBeTruthy();
  });

  it("the punch link stays the only primary action beside the install button (DS-B01)", () => {
    state.install = "prompt";
    show();
    expect(screen.getByRole("button", { name: "Pasang Aplikasi" }).className).not.toContain("bg-primary");
    expect(punchLink()?.className).toContain("bg-primary");
  });
});
