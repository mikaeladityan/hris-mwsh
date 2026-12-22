/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const router = vi.hoisted(() => ({ search: {} as Record<string, unknown>, navigate: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => router.navigate,
  useSearch: () => router.search,
}));
vi.mock("@/features/announcement/announcement.service", () => ({
  list: vi.fn(),
  detail: vi.fn(),
  version: vi.fn(),
  recipients: vi.fn(),
  audienceCount: vi.fn(),
  employeeLookup: vi.fn(),
  formConfig: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import * as announcementService from "@/features/announcement/announcement.service";
import {
  useAnnouncementDetail,
  useAnnouncementFormConfig,
  useAnnouncementList,
  useAnnouncementQuery,
  useAnnouncementRecipients,
  useAnnouncementTableState,
  useAnnouncementVersion,
  useAudienceCount,
  useEmployeeLookup,
} from "@/features/announcement/use.announcement";
import { PERMISSIONS } from "@/shared/permissions";

const ID = "11111111-1111-4111-8111-111111111111";

function makeWrapper(permissions: string[]) {
  const store = createStore();
  store.set(currentUserAtom, {
    id: "actor",
    email: "hr@example.test",
    status: "ACTIVE",
    role: "hr",
    permissions,
    is_system: false,
    profile: { first_name: "HR", last_name: null, photo: null },
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <Provider store={store}>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </Provider>
  );
  return { store, qc, wrapper };
}

afterEach(() => {
  vi.resetAllMocks();
  router.search = {};
});

describe("useAnnouncementTableState (FD04, AC36)", () => {
  it("reads the URL with the defaults page 1 and take 25", () => {
    router.search = { status: "DRAFT", company_id: "co-1", sortBy: "title", sortOrder: "asc" };
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.read]);
    const { result } = renderHook(() => useAnnouncementTableState(), { wrapper });
    expect(result.current.queryParams).toEqual({
      take: 25,
      page: 1,
      status: "DRAFT",
      company_id: "co-1",
      sortBy: "title",
      sortOrder: "asc",
    });
    expect(result.current.page).toBe(1);
    expect(result.current.take).toBe(25);
  });

  it("a filter or sort change resets the page to 1; a page change keeps the filters", () => {
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.read]);
    const { result } = renderHook(() => useAnnouncementTableState(), { wrapper });
    const apply = (call: number) => {
      const options = router.navigate.mock.calls[call]?.[0] as { search: (prev: Record<string, unknown>) => Record<string, unknown> };
      return options.search({ status: "DRAFT", page: 4 });
    };
    result.current.setStatus("PUBLISHED");
    result.current.setCompany("co-1");
    result.current.setSort("title", "desc");
    result.current.setPage(2);
    expect(apply(0)).toEqual({ status: "PUBLISHED", page: 1 });
    expect(apply(1)).toEqual({ status: "DRAFT", company_id: "co-1", page: 1 });
    expect(apply(2)).toEqual({ status: "DRAFT", sortBy: "title", sortOrder: "desc", page: 1 });
    expect(apply(3)).toEqual({ status: "DRAFT", page: 2 });
  });

  it("useAnnouncementQuery derives items and total and never fetches without announcement:read", async () => {
    vi.mocked(announcementService.list).mockResolvedValue({ items: [{ id: "a1" }], total: 7 } as never);
    const denied = makeWrapper([PERMISSIONS.announcement.manage]);
    renderHook(() => useAnnouncementQuery({}), { wrapper: denied.wrapper });
    expect(announcementService.list).not.toHaveBeenCalled();

    const { wrapper } = makeWrapper([PERMISSIONS.announcement.read]);
    const { result } = renderHook(() => useAnnouncementQuery({}), { wrapper });
    await waitFor(() => expect(result.current.total).toBe(7));
    expect(result.current.items).toEqual([{ id: "a1" }]);
  });
});

describe("READ hooks wait for announcement:read (L073; the API RequirePerm decides)", () => {
  it("useAnnouncementList loads the page with the URL filters (AC36)", async () => {
    const page = { items: [], total: 0, page: 1, take: 25, query: {} };
    vi.mocked(announcementService.list).mockResolvedValue(page as never);
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.read]);
    const { result } = renderHook(() => useAnnouncementList({ status: "PUBLISHED" }), { wrapper });
    await waitFor(() => expect(result.current.data).toEqual(page));
    expect(vi.mocked(announcementService.list).mock.calls).toEqual([[{ status: "PUBLISHED", take: 25 }]]);
  });

  it("no read fetches without announcement:read", () => {
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.manage]);
    renderHook(() => useAnnouncementList({}), { wrapper });
    renderHook(() => useAnnouncementDetail(ID), { wrapper });
    renderHook(() => useAnnouncementVersion(ID, 1), { wrapper });
    renderHook(() => useAnnouncementRecipients(ID, 1, {}), { wrapper });
    expect(announcementService.list).not.toHaveBeenCalled();
    expect(announcementService.detail).not.toHaveBeenCalled();
    expect(announcementService.version).not.toHaveBeenCalled();
    expect(announcementService.recipients).not.toHaveBeenCalled();
  });

  it("detail, version, and recipients wait for their ids", async () => {
    vi.mocked(announcementService.detail).mockResolvedValue({ id: ID } as never);
    vi.mocked(announcementService.recipients).mockResolvedValue({ items: [] } as never);
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.read]);
    renderHook(() => useAnnouncementDetail(undefined), { wrapper });
    renderHook(() => useAnnouncementRecipients(ID, undefined, {}), { wrapper });
    expect(announcementService.detail).not.toHaveBeenCalled();
    expect(announcementService.recipients).not.toHaveBeenCalled();

    const detail = renderHook(() => useAnnouncementDetail(ID), { wrapper });
    await waitFor(() => expect(detail.result.current.data).toEqual({ id: ID }));
    const recipients = renderHook(() => useAnnouncementRecipients(ID, 2, { ack_status: "pending" }), { wrapper });
    await waitFor(() => expect(recipients.result.current.data).toEqual({ items: [] }));
    expect(vi.mocked(announcementService.recipients).mock.calls).toEqual([[ID, 2, { ack_status: "pending", ack_take: 25 }]]);
  });
});

describe("helper reads of the form wait for announcement:manage (AC13, AC15, AC21)", () => {
  it("never fetch with announcement:read only", () => {
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.read]);
    renderHook(() => useAnnouncementFormConfig(), { wrapper });
    renderHook(() => useAudienceCount({ audience_mode: "filters", all_companies: true }), { wrapper });
    renderHook(() => useEmployeeLookup({ search: "bud" }), { wrapper });
    expect(announcementService.formConfig).not.toHaveBeenCalled();
    expect(announcementService.audienceCount).not.toHaveBeenCalled();
    expect(announcementService.employeeLookup).not.toHaveBeenCalled();
  });

  it("load with announcement:manage", async () => {
    vi.mocked(announcementService.formConfig).mockResolvedValue({ ack_required_default: true, default_display_days: 14 });
    vi.mocked(announcementService.audienceCount).mockResolvedValue({ matching_count: 12, fixed: false });
    vi.mocked(announcementService.employeeLookup).mockResolvedValue({ items: [] });
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.manage]);
    const config = renderHook(() => useAnnouncementFormConfig(), { wrapper });
    const count = renderHook(() => useAudienceCount({ audience_mode: "filters", all_companies: true }), { wrapper });
    const lookup = renderHook(() => useEmployeeLookup({ search: "bud" }), { wrapper });
    await waitFor(() => expect(config.result.current.data?.default_display_days).toBe(14));
    await waitFor(() => expect(count.result.current.data?.matching_count).toBe(12));
    await waitFor(() => expect(lookup.result.current.data).toEqual({ items: [] }));
  });

  it("useAudienceCount and useEmployeeLookup stay idle when the caller passes null", () => {
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.manage]);
    renderHook(() => useAudienceCount(null), { wrapper });
    renderHook(() => useEmployeeLookup(null), { wrapper });
    expect(announcementService.audienceCount).not.toHaveBeenCalled();
    expect(announcementService.employeeLookup).not.toHaveBeenCalled();
  });
});
