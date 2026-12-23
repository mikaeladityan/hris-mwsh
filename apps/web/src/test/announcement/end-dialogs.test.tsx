/** @vitest-environment jsdom */
// T31: the expire and archive dialogs (announcement/ui.md → Expire and archive dialogs; AC20, AC22, AC23; FS12, DS-M07).
// The real dialogs, submit flow, and notices; fakes only for the write hooks.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const mocks = vi.hoisted(() => ({
  expire: null as unknown,
  archive: null as unknown,
  expireArgs: vi.fn(),
  archiveArgs: vi.fn(),
  onOpenChange: vi.fn(),
}));

vi.mock("@/features/announcement/use.announcement-form", () => ({
  useFormAnnouncementExpire: (...args: unknown[]) => {
    mocks.expireArgs(...args.slice(1));
    return mocks.expire;
  },
  useFormAnnouncementArchive: (...args: unknown[]) => {
    mocks.archiveArgs(...args.slice(1));
    return mocks.archive;
  },
}));

import { ARCHIVE_DESCRIPTION, ArchiveDialog, EXPIRE_DESCRIPTION, ExpireDialog } from "@/features/announcement/components/end-dialogs";

const fakeWrite = () => ({
  submit: vi.fn().mockResolvedValue({ sent: true, response: {} }),
  resend: vi.fn().mockResolvedValue({ sent: true, response: {} }),
  settle: vi.fn().mockReturnValue(true),
  periksaData: vi.fn().mockResolvedValue(undefined),
  uncertain: false,
  lockedByOther: false,
  isSaving: false,
});
type FakeWrite = ReturnType<typeof fakeWrite>;

// reason: the slots are only passed through to the faked hooks
const SLOT = {} as never;

beforeEach(() => {
  mocks.expire = fakeWrite();
  mocks.archive = fakeWrite();
  for (const fn of [mocks.expireArgs, mocks.archiveArgs, mocks.onOpenChange]) fn.mockReset();
});
afterEach(cleanup);

describe("ExpireDialog (AC20)", () => {
  const renderExpire = () => render(<ExpireDialog open onOpenChange={mocks.onOpenChange} announcementId="an-1" number={2} slot={SLOT} />);

  it("says that recipients can no longer acknowledge, and expires the version of the page", async () => {
    renderExpire();
    expect(screen.getByText("Akhiri Pengumuman Sekarang?")).toBeTruthy();
    expect(screen.getByText(EXPIRE_DESCRIPTION)).toBeTruthy();
    expect(mocks.expireArgs).toHaveBeenCalledWith("an-1", 2);

    fireEvent.click(screen.getByRole("button", { name: "Akhiri Sekarang" }));

    await waitFor(() => expect((mocks.expire as FakeWrite).submit).toHaveBeenCalledWith({}));
    await waitFor(() => expect(mocks.onOpenChange).toHaveBeenCalledWith(false));
  });

  it("keeps the dialog open when the write fails, and settles the attempt", async () => {
    (mocks.expire as FakeWrite).submit.mockRejectedValue(new ApiClientError(409, "Versi tidak dapat diakhiri", { code: "INVALID_TRANSITION" }));
    renderExpire();
    fireEvent.click(screen.getByRole("button", { name: "Akhiri Sekarang" }));

    await waitFor(() => expect((mocks.expire as FakeWrite).settle).toHaveBeenCalled());
    expect(mocks.onOpenChange).not.toHaveBeenCalled();
  });

  it("renders nothing while closed", () => {
    render(<ExpireDialog open={false} onOpenChange={mocks.onOpenChange} announcementId="an-1" number={2} slot={SLOT} />);
    expect(screen.queryByText("Akhiri Pengumuman Sekarang?")).toBeNull();
    expect(mocks.expireArgs).not.toHaveBeenCalled();
  });

  it("shows the uncertain outcome with Kirim Ulang that resends the same attempt (AC23, FQ08)", async () => {
    (mocks.expire as FakeWrite).uncertain = true;
    renderExpire();

    expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

    await waitFor(() => expect((mocks.expire as FakeWrite).resend).toHaveBeenCalledTimes(1));
    expect((mocks.expire as FakeWrite).submit).not.toHaveBeenCalled();
  });
});

describe("ArchiveDialog (AC22)", () => {
  const renderArchive = () => render(<ArchiveDialog open onOpenChange={mocks.onOpenChange} announcementId="an-1" number={2} slot={SLOT} />);

  it("says that employees no longer see it, and archives the version of the page", async () => {
    renderArchive();
    expect(screen.getByText("Arsipkan Pengumuman?")).toBeTruthy();
    expect(screen.getByText(ARCHIVE_DESCRIPTION)).toBeTruthy();
    expect(mocks.archiveArgs).toHaveBeenCalledWith("an-1", 2);

    fireEvent.click(screen.getByRole("button", { name: "Arsipkan" }));

    await waitFor(() => expect((mocks.archive as FakeWrite).submit).toHaveBeenCalledWith({}));
    expect((mocks.expire as FakeWrite).submit).not.toHaveBeenCalled();
    await waitFor(() => expect(mocks.onOpenChange).toHaveBeenCalledWith(false));
  });

  it("asks before it closes while the outcome is uncertain (DS-M07)", async () => {
    (mocks.archive as FakeWrite).uncertain = true;
    renderArchive();

    fireEvent.click(screen.getByRole("button", { name: "Batal" }));

    expect(await screen.findByText("Tutup tanpa memastikan status?")).toBeTruthy();
    expect(mocks.onOpenChange).not.toHaveBeenCalled();
  });

  it("blocks the send while another form holds the slot", () => {
    (mocks.archive as FakeWrite).lockedByOther = true;
    renderArchive();
    expect(screen.getByRole("button", { name: "Arsipkan" }).hasAttribute("disabled")).toBe(true);
  });
});
