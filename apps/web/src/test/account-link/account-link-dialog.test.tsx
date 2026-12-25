/** @vitest-environment jsdom */
// T23: the shared dialog "Tautan Akun" and its confirms (auth/ui.md → AA Elements). The components take their calls as
// props. One group renders the dialog with the production issue hook and a real query client: it proves that the link
// never enters a cache (AA-AC2, AA-BR13).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  AccountLinkDialog,
  AccountLinkVoidConfirm,
  type AccountLinkStateRead,
} from "@/components/account-link";
import * as employeeService from "@/features/employee/employee.service";
import { useActionAccountLinkIssue } from "@/features/employee/use.employee";
import type { AccountLinkIssued } from "@/lib/account-link";
import { ApiClientError } from "@/lib/api-error";
import { notificationAtom } from "@/shared/store";

vi.mock("@/features/employee/employee.service", () => ({ issueAccountLink: vi.fn() }));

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

  it.each([
    [429, "RATE_LIMITED", "Terlalu banyak permintaan. Coba lagi beberapa menit lagi."],
    [503, "SERVICE_UNAVAILABLE", "Layanan sedang terganggu. Tidak ada tautan yang dibuat."],
  ])("%i shows its sentence and a retry that shows the link, because no link was made", async (status, code, sentence) => {
    const issue = vi.fn().mockRejectedValueOnce(new ApiClientError(status, "x", { code })).mockResolvedValueOnce(issued());
    renderDialog({ issue });
    expect(await screen.findByText(sentence)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
    expect(await screen.findByDisplayValue(LINK)).toBeTruthy();
    expect(issue).toHaveBeenCalledTimes(2);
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
  // LINK_CHANGED answers a send that held the old id L1. LINK_ALREADY_LIVE answers a first send that held no id.
  it.each([
    ["LINK_CHANGED", L1],
    ["LINK_ALREADY_LIVE", undefined],
  ])("%s loads the state, shows the confirm, and the confirm sends the new id L2", async (code, firstId) => {
    const issue = vi.fn().mockRejectedValueOnce(conflict(code)).mockResolvedValueOnce(issued({ link: LINK_2 }));
    const view = renderDialog({ issue, replaceLinkId: firstId });
    view.loadState.mockResolvedValue(live(L2, "2026-12-30T03:00:00Z"));
    expect(await screen.findByText("Buat tautan baru?")).toBeTruthy();
    expect(screen.getByText(/berlaku sampai 30 Desember 2026/)).toBeTruthy();
    expect(view.loadState).toHaveBeenCalledTimes(1);
    expect(issue.mock.calls).toEqual([[firstId]]);
    fireEvent.click(screen.getByRole("button", { name: "Buat Tautan Baru" }));
    expect(await screen.findByDisplayValue(LINK_2)).toBeTruthy();
    expect(issue.mock.calls).toEqual([[firstId], [L2]]);
  });
});

describe("dialog: unmount without open=false (AA-AC36)", () => {
  it("sends no issue when the page changes while the state read is pending", async () => {
    const issue = vi.fn().mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const view = renderDialog({ issue });
    let resolveState: (state: AccountLinkStateRead) => void = () => undefined;
    view.loadState.mockReturnValue(new Promise<AccountLinkStateRead>((r) => (resolveState = r)));
    fireEvent.click(await screen.findByRole("button", { name: "Buat Tautan Baru" }));
    await waitFor(() => expect(view.loadState).toHaveBeenCalledTimes(1));
    view.unmount();
    await act(async () => resolveState(none));
    expect(issue).toHaveBeenCalledTimes(1);
  });
});

describe("dialog with the production issue hook (AA-AC2, AA-BR13)", () => {
  it("leaves no token in the mutation cache or the query cache after the dialog closes", async () => {
    const TOKEN = "K".repeat(43);
    vi.mocked(employeeService.issueAccountLink).mockResolvedValue({ ...issued(), link: `https://hris.example/aktivasi#t=${TOKEN}` });
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    function Harness({ open }: { open: boolean }) {
      const action = useActionAccountLinkIssue("e1");
      return (
        <AccountLinkDialog
          open={open}
          onOpenChange={() => undefined}
          subject="MDL1 · Budi"
          greetingName="Budi"
          noun="Karyawan"
          issue={(id) => action.mutateAsync(id ? { replace_link_id: id } : {})}
          loadState={async () => none}
        />
      );
    }
    const mount = (open: boolean) => (
      <QueryClientProvider client={qc}>
        <Provider store={store}>
          <Harness open={open} />
        </Provider>
      </QueryClientProvider>
    );
    const view = render(mount(true));
    expect(await screen.findByDisplayValue(new RegExp(TOKEN))).toBeTruthy();
    const held = () =>
      JSON.stringify([
        ...qc.getMutationCache().getAll().map((m) => ({ data: m.state.data, variables: m.state.variables })),
        ...qc.getQueryCache().getAll().map((q) => q.state.data),
      ]);
    expect(held()).not.toContain(TOKEN);
    view.rerender(mount(false));
    expect(screen.queryByDisplayValue(new RegExp(TOKEN))).toBeNull();
    expect(held()).not.toContain(TOKEN);
    view.unmount();
    await waitFor(() => expect(qc.getMutationCache().getAll()).toHaveLength(0));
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

  it.each(["LINK_CHANGED", "LINK_NOT_LIVE"])("after %s the button is off, so the old link_id is not sent again", async (code) => {
    const onVoid = vi.fn().mockRejectedValue(conflict(code));
    setup(onVoid);
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Tautan" }));
    await screen.findByText(/Periksa status terbaru/);
    const button = screen.getByRole("button", { name: "Batalkan Tautan" }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    fireEvent.click(button);
    expect(onVoid).toHaveBeenCalledTimes(1);
    expect((screen.getByRole("button", { name: "Kembali" }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("a lost answer says the result is not sure, reloads the state, and does not offer the same void again (DS-M07)", async () => {
    const onVoid = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    const { onOpenChange, onStateChanged } = setup(onVoid);
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Tautan" }));
    expect(await screen.findByText("Pembatalan belum dapat dipastikan. Periksa status terbaru.")).toBeTruthy();
    expect(screen.queryByText(/tidak dapat dibatalkan/)).toBeNull();
    expect(onStateChanged).toHaveBeenCalledTimes(1);
    expect((screen.getByRole("button", { name: "Batalkan Tautan" }) as HTMLButtonElement).disabled).toBe(true);
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });

  it("a confirmed refusal such as 403 keeps the button on", async () => {
    const onVoid = vi.fn().mockRejectedValue(new ApiClientError(403, "x", { code: "FORBIDDEN" }));
    setup(onVoid);
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Tautan" }));
    await screen.findByText("Tautan tidak dapat dibatalkan. Anda tidak punya akses untuk aksi ini.");
    expect((screen.getByRole("button", { name: "Batalkan Tautan" }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("'Kembali' closes without a request", () => {
    const onVoid = vi.fn();
    const { onOpenChange } = setup(onVoid);
    fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(onVoid).not.toHaveBeenCalled();
  });
});
