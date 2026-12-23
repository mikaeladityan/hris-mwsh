/** @vitest-environment jsdom */
// T12 (session persistence): the card "Perangkat Aktif" on /me (ui.md → Card, States; SP-AC13, SP-BR22).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/sessions/sessions.service", () => ({
  list: vi.fn(),
  end: vi.fn(),
  endOthers: vi.fn(),
  reauth: vi.fn(),
}));

import { beginActAsAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { SessionsCard } from "@/features/me/sessions/components/sessions-card";
import * as sessionsService from "@/features/me/sessions/sessions.service";

const NOW = new Date("2026-12-23T12:00:00.000Z");
const iso = (ms: number) => new Date(NOW.getTime() - ms).toISOString();
const MIN = 60_000;
const DAY = 86_400_000;

const row = (id: string, label: string, ip: string, last: number, over: Record<string, unknown> = {}) => ({
  id,
  device_label: label,
  ip,
  last_ip: ip,
  started_at: iso(10 * DAY),
  last_seen_at: iso(last),
  expires_at: "2027-03-23T12:00:00.000Z",
  current: false,
  ...over,
});

const THREE = {
  items: [
    row("11111111-1111-4111-8111-111111111111", "Safari di iPhone", "182.2.x.x", 3 * DAY),
    row("22222222-2222-4222-8222-222222222222", "Chrome di Android", "103.10.x.x", 2 * MIN, { current: true }),
    row("33333333-3333-4333-8333-333333333333", "Chrome di Windows", "114.5.x.x", 6 * DAY),
  ],
  step_up_valid_until: null,
};

function renderCard(store = createStore()) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <Provider store={store}>
        <SessionsCard />
      </Provider>
    </QueryClientProvider>,
  );
  return { store, qc };
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe("SessionsCard: many sessions (SP-AC13)", () => {
  beforeEach(() => {
    vi.mocked(sessionsService.list).mockResolvedValue(THREE as never);
  });

  it("shows the title, the count, and one list item per session", async () => {
    renderCard();
    expect(await screen.findByText("3 perangkat masuk")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Perangkat Aktif" })).toBeTruthy();
    expect(screen.getAllByRole("listitem")).toHaveLength(3);
  });

  it("lists the current session first and marks only it with the badge text Perangkat ini", async () => {
    renderCard();
    await screen.findByText("3 perangkat masuk");
    const items = screen.getAllByRole("listitem");
    expect(within(items[0]!).getByText("Chrome di Android")).toBeTruthy();
    expect(screen.getAllByText("Perangkat ini")).toHaveLength(1);
    expect(within(items[0]!).getByText("Perangkat ini")).toBeTruthy();
  });

  it("shows the IP as the API sends it, the last use, and the absolute end, with an accessible long date", async () => {
    renderCard();
    await screen.findByText("3 perangkat masuk");
    expect(screen.getByText("182.2.x.x")).toBeTruthy();
    expect(screen.getByText(/2 menit lalu/)).toBeTruthy();
    expect(screen.getByText(/3 hari lalu/)).toBeTruthy();
    expect(screen.getAllByText("23 Mar 2027").length).toBeGreaterThan(0);
    expect(screen.getAllByText("23 Maret 2027").length).toBeGreaterThan(0);
  });

  it("offers Akhiri Sesi on the other rows only, and Akhiri Semua Sesi Lain in the header", async () => {
    renderCard();
    await screen.findByText("3 perangkat masuk");
    expect(screen.getAllByRole("button", { name: "Akhiri Sesi" })).toHaveLength(2);
    const current = screen.getAllByRole("listitem")[0]!;
    expect(within(current).queryByRole("button", { name: "Akhiri Sesi" })).toBeNull();
    expect(screen.getByRole("button", { name: "Akhiri Semua Sesi Lain" })).toBeTruthy();
  });

  it("never shows a user agent or a token", async () => {
    renderCard();
    await screen.findByText("3 perangkat masuk");
    expect(document.body.textContent ?? "").not.toMatch(/Mozilla|AppleWebKit|token/i);
  });

  it("does not truncate a long device label", async () => {
    const long = "Chrome di Windows dengan nama perangkat yang sangat panjang sekali untuk uji";
    vi.mocked(sessionsService.list).mockResolvedValue({ items: [row("44444444-4444-4444-8444-444444444444", long, "1.1.x.x", MIN, { current: true })], step_up_valid_until: null } as never);
    renderCard();
    const label = await screen.findByText(long);
    expect(label.className).not.toMatch(/truncate|line-clamp|text-ellipsis/);
  });
});

describe("SessionsCard: one session", () => {
  it("shows the current row and the plain statement, and no Akhiri Semua Sesi Lain", async () => {
    vi.mocked(sessionsService.list).mockResolvedValue({
      items: [row("22222222-2222-4222-8222-222222222222", "Chrome di Android", "103.10.x.x", MIN, { current: true })],
      step_up_valid_until: null,
    } as never);
    renderCard();
    expect(await screen.findByText("Tidak ada perangkat lain yang masuk.")).toBeTruthy();
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    expect(screen.queryByRole("button", { name: "Akhiri Semua Sesi Lain" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Akhiri Sesi" })).toBeNull();
  });
});

describe("SessionsCard: loading and error", () => {
  it("shows skeleton rows while the card loads (only the card waits)", async () => {
    vi.mocked(sessionsService.list).mockReturnValue(new Promise(() => undefined));
    renderCard();
    expect(screen.getByRole("heading", { name: "Perangkat Aktif" })).toBeTruthy();
    expect(document.querySelectorAll('[data-slot="skeleton"]').length).toBe(3);
  });

  it("shows an error alert with Coba Lagi, and reads the list again on click", async () => {
    vi.mocked(sessionsService.list).mockRejectedValueOnce(new Error("boom")).mockResolvedValueOnce(THREE as never);
    renderCard();
    expect(await screen.findByText("Daftar perangkat belum bisa dimuat.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
    expect(await screen.findByText("3 perangkat masuk")).toBeTruthy();
    expect(sessionsService.list).toHaveBeenCalledTimes(2);
  });
});

describe("SessionsCard: act-as (SP-BR22)", () => {
  it("renders nothing and does not call the API under an act-as session", async () => {
    const store = createStore();
    const target: AuthUser = {
      id: "t1",
      email: "t@example.test",
      status: "ACTIVE",
      role: "staff",
      permissions: [],
      profile: { first_name: "T", last_name: null, photo: null },
    };
    store.set(beginActAsAtom, {
      user: target,
      session: { target: { id: "t1", email: "t@example.test", name: "T" }, started_at: "2026-12-23T09:00:00.000Z", expires_at: "2026-12-23T10:00:00.000Z" },
    });
    renderCard(store);
    await waitFor(() => expect(screen.queryByRole("heading", { name: "Perangkat Aktif" })).toBeNull());
    expect(sessionsService.list).not.toHaveBeenCalled();
  });
});
