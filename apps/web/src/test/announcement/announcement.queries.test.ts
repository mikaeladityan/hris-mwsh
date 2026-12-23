import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/announcement/announcement.service", () => ({
  list: vi.fn(),
  detail: vi.fn(),
  version: vi.fn(),
  recipients: vi.fn(),
  audienceCount: vi.fn(),
  employeeLookup: vi.fn(),
  formConfig: vi.fn(),
}));

import * as announcementService from "@/features/announcement/announcement.service";
import {
  ANNOUNCEMENT_KEY,
  ANNOUNCEMENT_PAGE_SIZE,
  ANNOUNCEMENT_STALE_TIME,
  announcementQueries,
} from "@/features/announcement/announcement.queries";

afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";

describe("announcementQueries keys and list modes (FD05, FA06, ui.md L396)", () => {
  it("keeps the root constant and a 30 s stale time", () => {
    expect(ANNOUNCEMENT_KEY).toEqual(["announcement"]);
    expect(ANNOUNCEMENT_STALE_TIME).toBe(30_000);
    expect(ANNOUNCEMENT_PAGE_SIZE).toBe(25);
  });

  it("every read nests under the root and carries the account scope (FS02)", () => {
    for (const options of [
      announcementQueries.list("a1"),
      announcementQueries.detail("a1", ID),
      announcementQueries.version("a1", ID, 1),
      announcementQueries.recipients("a1", ID, 1),
      announcementQueries.audienceCount("a1", { audience_mode: "filters" }),
      announcementQueries.employeeLookup("a1", { search: "bud" }),
      announcementQueries.formConfig("a1"),
    ]) {
      expect(options.queryKey.slice(0, 2)).toEqual([...ANNOUNCEMENT_KEY, "a1"]);
    }
  });

  it("filters, page, and version split the keys", () => {
    expect(announcementQueries.list("a1", { page: 1 }).queryKey).not.toEqual(announcementQueries.list("a1", { page: 2 }).queryKey);
    expect(announcementQueries.list("a1", { status: "DRAFT" }).queryKey).not.toEqual(announcementQueries.list("a1", {}).queryKey);
    expect(announcementQueries.version("a1", ID, 1).queryKey).not.toEqual(announcementQueries.version("a1", ID, 2).queryKey);
    expect(announcementQueries.recipients("a1", ID, 1, { ack_status: "pending" }).queryKey).not.toEqual(
      announcementQueries.recipients("a1", ID, 1, {}).queryKey,
    );
    expect(announcementQueries.list("a1").queryKey).not.toEqual(announcementQueries.list("a2").queryKey);
  });

  it("the list, the detail, and the recipient list use 30 s; the audience count is never stale-cached", () => {
    expect(announcementQueries.list("a1").staleTime).toBe(30_000);
    expect(announcementQueries.detail("a1", ID).staleTime).toBe(30_000);
    expect(announcementQueries.recipients("a1", ID, 1).staleTime).toBe(30_000);
    expect(announcementQueries.audienceCount("a1", {}).staleTime).toBe(0);
  });

  it("the list and the recipient list ask for 25 rows unless the URL says otherwise", async () => {
    vi.mocked(announcementService.list).mockResolvedValue({ items: [] } as never);
    vi.mocked(announcementService.recipients).mockResolvedValue({ items: [] } as never);
    await announcementQueries.list("a1", { page: 2 }).queryFn?.({} as never);
    await announcementQueries.list("a1", { take: 50 }).queryFn?.({} as never);
    await announcementQueries.recipients("a1", ID, 3, { ack_page: 2 }).queryFn?.({} as never);
    expect(vi.mocked(announcementService.list).mock.calls).toEqual([[{ page: 2, take: 25 }], [{ take: 50 }]]);
    expect(vi.mocked(announcementService.recipients).mock.calls).toEqual([[ID, 3, { ack_page: 2, ack_take: 25 }]]);
  });

  it("the detail holds the whole version history: no paging params", async () => {
    vi.mocked(announcementService.detail).mockResolvedValue({ id: ID } as never);
    await announcementQueries.detail("a1", ID).queryFn?.({} as never);
    expect(vi.mocked(announcementService.detail).mock.calls).toEqual([[ID]]);
  });
});
