/** @vitest-environment jsdom */
// T23: the shared dialog "Tautan Akun" and its confirms (auth/ui.md → AA Elements). The components take their calls as
// props, so the test renders them with no query client: that proves the link never enters a cache (AA-AC2).
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  AccountLinkDialog,
  AccountLinkVoidConfirm,
  type AccountLinkStateRead,
} from "@/components/account-link";
import type { AccountLinkIssued } from "@/lib/account-link";
import { ApiClientError } from "@/lib/api-error";
import { notificationAtom } from "@/shared/store";

const LINK = `https://hris.example/aktivasi#t=${"H".repeat(43)}`;
const LINK_2 = `https://hris.example/aktivasi#t=${"J".repeat(43)}`;
const L1 = "11111111-1111-4111-8111-111111111111";
const L2 = "22222222-2222-4222-8222-222222222222";
const issued = (over: Partial<AccountLinkIssued> = {}): AccountLinkIssued => ({
  link: LINK,
  purpose: "ACTIVATE",
  expires_at: "2026-12-31T03:00:00Z",
  whatsapp_number: "628123456789",
  ...over,
});
const live = (id: string, at = "2026-12-30T03:00:00Z"): AccountLinkStateRead => ({ link_state: "LIVE", link_id: id, link_expires_at: at });
const none: AccountLinkStateRead = { link_state: "NONE", link_id: null, link_expires_at: null };
const conflict = (code: string) => new ApiClientError(409, "server text", { code });

let store = createStore();
const wrap = (node: ReactNode) => <Provider store={store}>{node}</Provider>;

function renderDialog(props: Partial<Omit<React.ComponentProps<typeof AccountLinkDialog>, "loadState">> & Pick<React.ComponentProps<typeof AccountLinkDialog>, "issue">) {
  const onOpenChange = vi.fn();
  const loadState = vi.fn<() => Promise<AccountLinkStateRead>>();
  const base = {
    open: true,
    onOpenChange,
    subject: "MDL202612220042 · Budi Santoso",
    greetingName: "Budi",
    noun: "Karyawan" as const,
    loadState,
  };
  const ui = (p: Partial<React.ComponentProps<typeof AccountLinkDialog>> = {}) => wrap(<AccountLinkDialog {...base} {...props} {...p} />);
  const view = render(ui());
  return { ...view, onOpenChange, loadState, rerenderWith: (p: Partial<React.ComponentProps<typeof AccountLinkDialog>>) => view.rerender(ui(p)) };
}

beforeEach(() => {
  store = createStore();
});
afterEach(() => cleanup());

describe("dialog: link shown once (AA-AC2, AA-AC3)", () => {
  it("opens busy, then shows the title of the purpose, the warning, the subject, the link, and the expiry", async () => {
    let resolve: (value: AccountLinkIssued) => void = () => undefined;
    const issue = vi.fn(() => new Promise<AccountLinkIssued>((r) => (resolve = r)));
    renderDialog({ issue });
    expect(screen.getByRole("status")).toBeTruthy();
    expect(screen.queryByDisplayValue(LINK)).toBeNull();
    await act(async () => resolve(issued({ purpose: "RESET" })));
    expect(await screen.findByText("Tautan Reset Kata Sandi")).toBeTruthy();
    expect(screen.getByText(/Tautan ini hanya tampil sekarang/)).toBeTruthy();
    expect(screen.getByText(/MDL202612220042 · Budi Santoso/)).toBeTruthy();
    expect((screen.getByLabelText("Tautan") as HTMLInputElement).value).toBe(LINK);
    expect(screen.getByText("Berlaku sampai 31 Desember 2026, 10.00")).toBeTruthy();
    expect(issue).toHaveBeenCalledTimes(1);
    expect(issue).toHaveBeenCalledWith(undefined);
  });

  it("titles an activation link 'Tautan Aktivasi' from the answer, not from the button", async () => {
    renderDialog({ issue: vi.fn().mockResolvedValue(issued({ purpose: "ACTIVATE" })) });
    expect(await screen.findByText("Tautan Aktivasi")).toBeTruthy();
  });

  it("sends the confirmed replace id of the opener once", async () => {
    const issue = vi.fn().mockResolvedValue(issued());
    renderDialog({ issue, replaceLinkId: L1 });
    await screen.findByLabelText("Tautan");
    expect(issue.mock.calls).toEqual([[L1]]);
  });

  it("drops the link when the dialog closes and asks the server again on the next open (gone on close)", async () => {
    const issue = vi.fn().mockResolvedValueOnce(issued()).mockResolvedValueOnce(issued({ link: LINK_2 }));
    const view = renderDialog({ issue });
    await screen.findByDisplayValue(LINK);
    view.rerenderWith({ open: false });
    expect(screen.queryByDisplayValue(LINK)).toBeNull();
    expect(document.body.textContent).not.toContain("#t=");
    view.rerenderWith({ open: true });
    expect(await screen.findByDisplayValue(LINK_2)).toBeTruthy();
    expect(issue).toHaveBeenCalledTimes(2);
  });

  it("copies the link and shows the toast 'Tautan disalin'", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    renderDialog({ issue: vi.fn().mockResolvedValue(issued()) });
    fireEvent.click(await screen.findByRole("button", { name: "Salin Tautan" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(LINK));
    await waitFor(() => expect(store.get(notificationAtom).message).toBe("Tautan disalin"));
  });

  it("does not close while the request runs, and closes with 'Tutup' afterwards", async () => {
    let resolve: (value: AccountLinkIssued) => void = () => undefined;
    const issue = vi.fn(() => new Promise<AccountLinkIssued>((r) => (resolve = r)));
    const view = renderDialog({ issue });
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    expect(view.onOpenChange).not.toHaveBeenCalled();
    await act(async () => resolve(issued()));
    fireEvent.click(await screen.findByRole("button", { name: "Tutup" }));
    expect(view.onOpenChange).toHaveBeenCalledWith(false);
  });
});

describe("dialog: WhatsApp button (AA-AC18)", () => {
  it("is an anchor to wa.me with a new tab and a safe rel when a number exists", async () => {
    renderDialog({ issue: vi.fn().mockResolvedValue(issued()) });
    const anchor = (await screen.findByRole("link", { name: /Kirim lewat WhatsApp/ })) as HTMLAnchorElement;
    expect(anchor.href.startsWith("https://wa.me/628123456789?text=")).toBe(true);
    expect(anchor.target).toBe("_blank");
    expect(anchor.rel).toBe("noopener noreferrer");
    expect(decodeURIComponent(anchor.href)).toContain("Halo Budi.");
  });

  it("is hidden without a number, and the copy button stays", async () => {
    renderDialog({ issue: vi.fn().mockResolvedValue(issued({ whatsapp_number: null })) });
    await screen.findByRole("button", { name: "Salin Tautan" });
    expect(screen.queryByRole("link", { name: /WhatsApp/ })).toBeNull();
  });
});

describe("dialog: errors (ui.md → AA States)", () => {
  it("409 ACCOUNT_SUSPENDED shows its sentence and no retry", async () => {
    renderDialog({ issue: vi.fn().mockRejectedValue(conflict("ACCOUNT_SUSPENDED")) });
    expect(await screen.findByText("Tautan tidak dapat dibuat. Akun ditangguhkan. Aktifkan akun lebih dulu.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Coba Lagi" })).toBeNull();
  });

  it("404 names the employee", async () => {
    renderDialog({ issue: vi.fn().mockRejectedValue(new ApiClientError(404, "x", { code: "NOT_FOUND" })) });
    expect(await screen.findByText("Tautan tidak dapat dibuat. Karyawan tidak ditemukan.")).toBeTruthy();
  });

  it("429 and 503 show their sentences and allow a retry, because no link was made", async () => {
    const issue = vi.fn().mockRejectedValueOnce(new ApiClientError(429, "x", { code: "RATE_LIMITED" })).mockResolvedValueOnce(issued());
    renderDialog({ issue });
    expect(await screen.findByText("Terlalu banyak permintaan. Coba lagi beberapa menit lagi.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
    expect(await screen.findByDisplayValue(LINK)).toBeTruthy();
    cleanup();

    renderDialog({ issue: vi.fn().mockRejectedValue(new ApiClientError(503, "x", { code: "SERVICE_UNAVAILABLE" })) });
    expect(await screen.findByText("Layanan sedang terganggu. Tidak ada tautan yang dibuat.")).toBeTruthy();
  });
});

describe("dialog: lost answer (AA-AC36)", () => {
  const lostIssue = () => vi.fn().mockRejectedValueOnce(new TypeError("Failed to fetch"));

  it("shows the warning and 'Buat Tautan Baru', and sends no request on its own", async () => {
    const issue = lostIssue();
    renderDialog({ issue });
    expect(await screen.findByText("Tautan mungkin sudah dibuat, tetapi tidak terbaca.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Buat Tautan Baru" })).toBeTruthy();
    expect(issue).toHaveBeenCalledTimes(1);
  });

  it("loads the state first and sends no issue until the confirm is clicked; the confirm shows a link that another HR made", async () => {
    const issue = lostIssue().mockResolvedValueOnce(issued({ link: LINK_2 }));
    const view = renderDialog({ issue });
    view.loadState.mockResolvedValue(live(L2, "2026-12-30T03:00:00Z"));
    fireEvent.click(await screen.findByRole("button", { name: "Buat Tautan Baru" }));
    expect(await screen.findByText("Buat tautan baru?")).toBeTruthy();
    expect(screen.getByText(/berlaku sampai 30 Desember 2026/)).toBeTruthy();
    expect(view.loadState).toHaveBeenCalledTimes(1);
    expect(issue).toHaveBeenCalledTimes(1);
    // the confirm sends the id that it shows
    const confirmButtons = screen.getAllByRole("button", { name: "Buat Tautan Baru" });
    fireEvent.click(confirmButtons[confirmButtons.length - 1] as HTMLElement);
    expect(await screen.findByDisplayValue(LINK_2)).toBeTruthy();
    expect(issue.mock.calls).toEqual([[undefined], [L2]]);
  });

  it("cancel of the confirm sends nothing and closes; the other link stays live", async () => {
    const issue = lostIssue();
    const view = renderDialog({ issue });
    view.loadState.mockResolvedValue(live(L2));
    fireEvent.click(await screen.findByRole("button", { name: "Buat Tautan Baru" }));
    await screen.findByText("Buat tautan baru?");
    fireEvent.click(screen.getByRole("button", { name: "Batal" }));
    expect(view.onOpenChange).toHaveBeenCalledWith(false);
    expect(issue).toHaveBeenCalledTimes(1);
  });

  it("issues without an id when the reload shows no live link", async () => {
    const issue = lostIssue().mockResolvedValueOnce(issued());
    const view = renderDialog({ issue });
    view.loadState.mockResolvedValue(none);
    fireEvent.click(await screen.findByRole("button", { name: "Buat Tautan Baru" }));
    expect(await screen.findByDisplayValue(LINK)).toBeTruthy();
    expect(issue.mock.calls).toEqual([[undefined], [undefined]]);
    expect(screen.queryByText("Buat tautan baru?")).toBeNull();
  });

  it("shows a retry when the state cannot be loaded, and still sends no issue", async () => {
    const issue = lostIssue();
    const view = renderDialog({ issue });
    view.loadState.mockRejectedValue(new ApiClientError(503, "x", { code: "SERVICE_UNAVAILABLE" }));
    fireEvent.click(await screen.findByRole("button", { name: "Buat Tautan Baru" }));
    expect(await screen.findByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    expect(issue).toHaveBeenCalledTimes(1);
  });
});

describe("dialog: LINK_CHANGED reloads the state (AA-AC36)", () => {
  it.each(["LINK_CHANGED", "LINK_ALREADY_LIVE"])("%s loads the state and shows the confirm again", async (code) => {
    const issue = vi.fn().mockRejectedValueOnce(conflict(code));
    const view = renderDialog({ issue, replaceLinkId: L1 });
    view.loadState.mockResolvedValue(live(L2));
    expect(await screen.findByText("Buat tautan baru?")).toBeTruthy();
    expect(view.loadState).toHaveBeenCalledTimes(1);
    expect(issue).toHaveBeenCalledTimes(1);
  });
});

describe("void confirm (AA-AC8, AA-AC39)", () => {
  const setup = (onVoid: (id: string) => Promise<unknown>) => {
    const onOpenChange = vi.fn();
    const onStateChanged = vi.fn();
    render(wrap(<AccountLinkVoidConfirm open onOpenChange={onOpenChange} linkId={L1} onVoid={onVoid} onStateChanged={onStateChanged} />));
    return { onOpenChange, onStateChanged };
  };

  it("shows the title and text, and sends the link_id of the shown link", async () => {
    const onVoid = vi.fn().mockResolvedValue(undefined);
    const { onOpenChange } = setup(onVoid);
    expect(screen.getByText("Batalkan tautan?")).toBeTruthy();
    expect(screen.getByText(/Kata sandi dan sesi tidak berubah/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Tautan" }));
    await waitFor(() => expect(onVoid).toHaveBeenCalledWith(L1));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(store.get(notificationAtom).message).toBe("Tautan dibatalkan");
  });

  it("on LINK_CHANGED shows the sentence, keeps the dialog open, and reloads the state", async () => {
    const { onOpenChange, onStateChanged } = setup(vi.fn().mockRejectedValue(conflict("LINK_CHANGED")));
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Tautan" }));
    expect(await screen.findByText("Tautan sudah berubah. Periksa status terbaru.")).toBeTruthy();
    expect(onStateChanged).toHaveBeenCalledTimes(1);
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });

  it("'Kembali' closes without a request", () => {
    const onVoid = vi.fn();
    const { onOpenChange } = setup(onVoid);
    fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(onVoid).not.toHaveBeenCalled();
  });
});
