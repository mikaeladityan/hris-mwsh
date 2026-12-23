/** @vitest-environment jsdom */
// T12 (session persistence): the confirm dialogs with the step-up field (ui.md → Dialog errors; SP-AC14, SP-AC15, SP-AB11).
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

import { ApiClientError } from "@/lib/api-error";
import { SessionsCard } from "@/features/me/sessions/components/sessions-card";
import * as sessionsService from "@/features/me/sessions/sessions.service";
import { errorAtom, notificationAtom } from "@/shared/store";

const NOW = new Date("2026-12-23T12:00:00.000Z");
const IPHONE = "11111111-1111-4111-8111-111111111111";
const WIN = "33333333-3333-4333-8333-333333333333";

const row = (id: string, label: string, current = false) => ({
  id,
  device_label: label,
  ip: "1.1.x.x",
  last_ip: "1.1.x.x",
  started_at: "2026-12-20T12:00:00.000Z",
  last_seen_at: "2026-12-23T11:00:00.000Z",
  expires_at: "2027-03-23T12:00:00.000Z",
  current,
});

const list = (stepUp: string | null) => ({
  items: [row("22222222-2222-4222-8222-222222222222", "Chrome di Android", true), row(IPHONE, "Safari di iPhone"), row(WIN, "Chrome di Windows")],
  step_up_valid_until: stepUp,
});

const FUTURE = "2026-12-23T12:04:00.000Z";
const reauthRequired = () => new ApiClientError(403, "Recent authentication required", { code: "REAUTH_REQUIRED" });

let store = createStore();
function renderCard() {
  store = createStore();
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <Provider store={store}>
        <SessionsCard />
      </Provider>
    </QueryClientProvider>,
  );
}

async function openOne(label = "Safari di iPhone") {
  await screen.findByText("3 perangkat masuk");
  const item = screen.getAllByRole("listitem").find((li) => within(li).queryByText(label))!;
  fireEvent.click(within(item).getByRole("button", { name: "Akhiri Sesi" }));
  return screen.findByRole("dialog");
}

const typePassword = (value: string) => fireEvent.change(screen.getByLabelText(/Kata Sandi/), { target: { value } });
const confirmButton = (dialog: HTMLElement, name: string) => within(dialog).getByRole("button", { name });

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(NOW);
  vi.mocked(sessionsService.list).mockResolvedValue(list(null) as never);
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe("dialog Akhiri sesi ini? (SP-AC14, SP-AC15)", () => {
  it("names the device and the consequence, with Batal and the destructive confirm", async () => {
    renderCard();
    const dialog = await openOne();
    expect(within(dialog).getByText("Akhiri sesi ini?")).toBeTruthy();
    expect(within(dialog).getByText(/Perangkat "Safari di iPhone" akan keluar dan perlu masuk lagi\. Tindakan ini tidak dapat dibatalkan\./)).toBeTruthy();
    expect(confirmButton(dialog, "Batal")).toBeTruthy();
    expect(confirmButton(dialog, "Akhiri Sesi")).toBeTruthy();
  });

  it("shows the Kata Sandi field when the step-up window was never opened", async () => {
    renderCard();
    const dialog = await openOne();
    expect(within(dialog).getByLabelText(/Kata Sandi/)).toBeTruthy();
  });

  it("shows the field when the window has passed", async () => {
    vi.mocked(sessionsService.list).mockResolvedValue(list("2026-12-23T11:59:00.000Z") as never);
    renderCard();
    const dialog = await openOne();
    expect(within(dialog).getByLabelText(/Kata Sandi/)).toBeTruthy();
  });

  it("hides the field while the window is open, and sends the end without a reauth call", async () => {
    vi.mocked(sessionsService.list).mockResolvedValue(list(FUTURE) as never);
    vi.mocked(sessionsService.end).mockResolvedValue({ ok: true } as never);
    renderCard();
    const dialog = await openOne();
    expect(within(dialog).queryByLabelText(/Kata Sandi/)).toBeNull();
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));
    await waitFor(() => expect(sessionsService.end).toHaveBeenCalledWith(IPHONE));
    expect(sessionsService.reauth).not.toHaveBeenCalled();
  });

  it("enters the password first (reauth), then ends the session, closes, toasts, and reads the list again", async () => {
    const order: string[] = [];
    vi.mocked(sessionsService.reauth).mockImplementation(async () => {
      order.push("reauth");
      return { valid_until: FUTURE };
    });
    vi.mocked(sessionsService.end).mockImplementation(async () => {
      order.push("end");
      return { ok: true } as never;
    });
    renderCard();
    const dialog = await openOne();
    typePassword("Rahasia#1");
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(order).toEqual(["reauth", "end"]);
    expect(sessionsService.reauth).toHaveBeenCalledWith({ password: "Rahasia#1" });
    expect(sessionsService.end).toHaveBeenCalledWith(IPHONE);
    expect(store.get(notificationAtom)).toMatchObject({ message: "Sesi diakhiri" });
    await waitFor(() => expect(vi.mocked(sessionsService.list).mock.calls.length).toBeGreaterThan(1));
  });

  it("does not send an empty password", async () => {
    renderCard();
    const dialog = await openOne();
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));
    await waitFor(() => expect(within(dialog).getByText(/tidak boleh kosong|wajib diisi/i)).toBeTruthy());
    expect(sessionsService.reauth).not.toHaveBeenCalled();
    expect(sessionsService.end).not.toHaveBeenCalled();
  });

  it("Batal closes and calls nothing", async () => {
    renderCard();
    const dialog = await openOne();
    fireEvent.click(confirmButton(dialog, "Batal"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(sessionsService.reauth).not.toHaveBeenCalled();
    expect(sessionsService.end).not.toHaveBeenCalled();
  });

  it("starts every open with an empty password field", async () => {
    vi.mocked(sessionsService.reauth).mockRejectedValue(new ApiClientError(401, "Invalid credentials", { code: "UNAUTHORIZED" }));
    renderCard();
    let dialog = await openOne();
    typePassword("salah");
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));
    await within(dialog).findByText("Kata sandi salah.");
    fireEvent.click(confirmButton(dialog, "Batal"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    dialog = await openOne();
    expect((screen.getByLabelText(/Kata Sandi/) as HTMLInputElement).value).toBe("");
    expect(within(dialog).queryByText("Kata sandi salah.")).toBeNull();
  });
});

describe("dialog errors (ui.md → Error handling)", () => {
  it("wrong password (401 of reauth): the error is at the field, the dialog stays, and no end is sent", async () => {
    vi.mocked(sessionsService.reauth).mockRejectedValue(new ApiClientError(401, "Invalid credentials", { code: "UNAUTHORIZED" }));
    renderCard();
    const dialog = await openOne();
    typePassword("salah");
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));
    expect(await within(dialog).findByText("Kata sandi salah.")).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(sessionsService.end).not.toHaveBeenCalled();
  });

  it("429: an alert in the dialog body", async () => {
    vi.mocked(sessionsService.reauth).mockRejectedValue(new ApiClientError(429, "Too many requests", { code: "TOO_MANY_REQUESTS" }));
    renderCard();
    const dialog = await openOne();
    typePassword("x");
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));
    const alert = await within(dialog).findByRole("alert");
    expect(alert.textContent).toContain("Terlalu banyak percobaan. Coba lagi beberapa menit lagi.");
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("403 REAUTH_REQUIRED (the window ended between list and click): the field appears and no error text shows", async () => {
    vi.mocked(sessionsService.list).mockResolvedValue(list(FUTURE) as never);
    vi.mocked(sessionsService.end).mockRejectedValueOnce(reauthRequired());
    renderCard();
    const dialog = await openOne();
    expect(within(dialog).queryByLabelText(/Kata Sandi/)).toBeNull();
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));
    expect(await within(dialog).findByLabelText(/Kata Sandi/)).toBeTruthy();
    expect(within(dialog).queryByRole("alert")).toBeNull();
    expect(store.get(errorAtom).message).toBe("");
  });

  it("404 (the session ended already): closes, toasts Sesi sudah berakhir, and reads the list again", async () => {
    vi.mocked(sessionsService.list).mockResolvedValue(list(FUTURE) as never);
    vi.mocked(sessionsService.end).mockRejectedValue(new ApiClientError(404, "Not found", { code: "NOT_FOUND" }));
    renderCard();
    const dialog = await openOne();
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(store.get(notificationAtom)).toMatchObject({ message: "Sesi sudah berakhir" });
    await waitFor(() => expect(vi.mocked(sessionsService.list).mock.calls.length).toBeGreaterThan(1));
  });

  it("answer lost: a warning Status belum pasti, the primary becomes Kirim Ulang, and a repeat is safe", async () => {
    vi.mocked(sessionsService.list).mockResolvedValue(list(FUTURE) as never);
    vi.mocked(sessionsService.end).mockRejectedValueOnce(new TypeError("fetch failed")).mockResolvedValueOnce({ ok: true } as never);
    renderCard();
    const dialog = await openOne();
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));
    expect(await within(dialog).findByText(/Status belum pasti/)).toBeTruthy();
    fireEvent.click(confirmButton(dialog, "Kirim Ulang"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(sessionsService.end).toHaveBeenCalledTimes(2);
  });

  it("a confirmed 5xx failure: the toast channel and the dialog stays", async () => {
    vi.mocked(sessionsService.list).mockResolvedValue(list(FUTURE) as never);
    vi.mocked(sessionsService.end).mockRejectedValue(new ApiClientError(503, "Layanan sedang tidak tersedia", { code: "SESSION_BUSY" }));
    renderCard();
    const dialog = await openOne();
    fireEvent.click(confirmButton(dialog, "Akhiri Sesi"));
    await waitFor(() => expect(store.get(errorAtom).message).not.toBe(""));
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(within(dialog).queryByText(/Status belum pasti/)).toBeNull();
  });
});

describe("dialog Akhiri semua sesi lain?", () => {
  async function openOthers() {
    await screen.findByText("3 perangkat masuk");
    fireEvent.click(screen.getByRole("button", { name: "Akhiri Semua Sesi Lain" }));
    return screen.findByRole("dialog");
  }

  it("counts the other devices and says that this device stays", async () => {
    renderCard();
    const dialog = await openOthers();
    expect(within(dialog).getByText("Akhiri semua sesi lain?")).toBeTruthy();
    expect(within(dialog).getByText("2 perangkat lain akan keluar dan perlu masuk lagi. Perangkat ini tetap masuk.")).toBeTruthy();
  });

  it("enters the password, ends the others, and toasts the count from the answer", async () => {
    vi.mocked(sessionsService.reauth).mockResolvedValue({ valid_until: FUTURE });
    vi.mocked(sessionsService.endOthers).mockResolvedValue({ ended: 2 });
    renderCard();
    const dialog = await openOthers();
    typePassword("Rahasia#1");
    fireEvent.click(confirmButton(dialog, "Akhiri Semua Sesi Lain"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(sessionsService.reauth).toHaveBeenCalledWith({ password: "Rahasia#1" });
    expect(sessionsService.endOthers).toHaveBeenCalledTimes(1);
    expect(store.get(notificationAtom)).toMatchObject({ message: "2 sesi diakhiri" });
  });

  it("without the field when the window is open, and without a reauth call", async () => {
    vi.mocked(sessionsService.list).mockResolvedValue(list(FUTURE) as never);
    vi.mocked(sessionsService.endOthers).mockResolvedValue({ ended: 2 });
    renderCard();
    const dialog = await openOthers();
    expect(within(dialog).queryByLabelText(/Kata Sandi/)).toBeNull();
    fireEvent.click(confirmButton(dialog, "Akhiri Semua Sesi Lain"));
    await waitFor(() => expect(sessionsService.endOthers).toHaveBeenCalled());
    expect(sessionsService.reauth).not.toHaveBeenCalled();
  });

  it("wrong password shows the field error and ends nothing", async () => {
    vi.mocked(sessionsService.reauth).mockRejectedValue(new ApiClientError(401, "Invalid credentials", { code: "UNAUTHORIZED" }));
    renderCard();
    const dialog = await openOthers();
    typePassword("salah");
    fireEvent.click(confirmButton(dialog, "Akhiri Semua Sesi Lain"));
    expect(await within(dialog).findByText("Kata sandi salah.")).toBeTruthy();
    expect(sessionsService.endOthers).not.toHaveBeenCalled();
  });
});
