import { useCallback, useMemo } from "react";
import { skipToken, useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import type { QueryAnnouncementAudienceCountDTO, QueryAnnouncementEmployeeLookupDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import type { QueryAnnouncementDetailDTO, QueryAnnouncementDTO } from "@hris/shared/announcement/announcement-query.schema";
import { ANNOUNCEMENT_PAGE_SIZE, announcementQueries } from "./announcement.queries";

// `useSearch` resolves `from` against the route ID (group included);
// `useNavigate` resolves `from` against the fullPath (group stripped).
const LIST_ROUTE_ID = "/(application)/announcement/";
const LIST_ROUTE_PATH = "/announcement/";

/** Page size of the HR list (`announcement/ui.md` → List loading mode, ADR 0026). */
export const ANNOUNCEMENT_LIST_TAKE = ANNOUNCEMENT_PAGE_SIZE;

// ── READ ──────────────────────────────────────────────────────────────────────
// Each read waits for its key and for the signed-in account (L073). The API `RequirePerm` stays the authority.

/** The HR list `/announcement`. */
export function useAnnouncementList(params: QueryAnnouncementDTO) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = announcementQueries.list(user?.id ?? "", params);
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.announcement.read) ? options.queryFn : skipToken });
}

/** The list page with derived totals for the list component. */
export function useAnnouncementQuery(params: QueryAnnouncementDTO) {
  const q = useAnnouncementList(params);
  return {
    items: q.data?.items ?? [],
    total: q.data?.total ?? 0,
    isLoading: q.isLoading,
    isFetching: q.isFetching,
    isError: q.isError,
    refetch: q.refetch,
  };
}

/** The detail with the audience, the current version, an open correction, and the whole version history. */
export function useAnnouncementDetail(id: string | undefined) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = announcementQueries.detail(user?.id ?? "", id ?? "");
  return useQuery({ ...options, queryFn: id && user && has(PERMISSIONS.announcement.read) ? options.queryFn : skipToken });
}

/** One version with its counts (the version select of the detail). */
export function useAnnouncementVersion(id: string | undefined, number: number | undefined) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = announcementQueries.version(user?.id ?? "", id ?? "", number ?? 0);
  return useQuery({
    ...options,
    queryFn: id && number !== undefined && user && has(PERMISSIONS.announcement.read) ? options.queryFn : skipToken,
  });
}

/** The recipient table of one version; `state` is the URL state of the detail (`ack_*`). */
export function useAnnouncementRecipients(id: string | undefined, number: number | undefined, state: QueryAnnouncementDetailDTO) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = announcementQueries.recipients(user?.id ?? "", id ?? "", number ?? 0, state);
  return useQuery({
    ...options,
    queryFn: id && number !== undefined && user && has(PERMISSIONS.announcement.read) ? options.queryFn : skipToken,
  });
}

// ── TableState of the HR list — URL state via TanStack Router (FD04) ──────────
// A filter or sort change resets `page` to 1. No search box: the list has no text search (`api.md` #1).
export function useAnnouncementTableState() {
  const navigate = useNavigate({ from: LIST_ROUTE_PATH });
  const search = useSearch({ from: LIST_ROUTE_ID });
  const patch = useCallback(
    (next: Partial<QueryAnnouncementDTO>) =>
      navigate({
        from: LIST_ROUTE_PATH,
        search: (prev: QueryAnnouncementDTO) => ({ ...prev, ...next }),
      }),
    [navigate],
  );

  const queryParams = useMemo<QueryAnnouncementDTO>(
    () => ({
      take: search.take ?? ANNOUNCEMENT_LIST_TAKE,
      page: search.page ?? 1,
      status: search.status,
      company_id: search.company_id,
      sortBy: search.sortBy,
      sortOrder: search.sortOrder,
    }),
    [search],
  );

  return {
    queryParams,
    page: queryParams.page ?? 1,
    take: queryParams.take ?? ANNOUNCEMENT_LIST_TAKE,
    setPage: (page: number) => patch({ page }),
    setStatus: (status?: QueryAnnouncementDTO["status"]) => patch({ status, page: 1 }),
    setCompany: (company_id?: string) => patch({ company_id, page: 1 }),
    setSort: (sortBy?: QueryAnnouncementDTO["sortBy"], sortOrder?: QueryAnnouncementDTO["sortOrder"]) =>
      patch({ sortBy, sortOrder, page: 1 }),
  };
}

// The helper reads of the form need `announcement:manage` (api.md #14-#16).

/** "Jumlah penerima hari ini". `null` keeps the read idle until the audience is complete. */
export function useAudienceCount(query: QueryAnnouncementAudienceCountDTO | null) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = announcementQueries.audienceCount(user?.id ?? "", query ?? {});
  return useQuery({ ...options, queryFn: query && user && has(PERMISSIONS.announcement.manage) ? options.queryFn : skipToken });
}

/** The employee picker. `null` keeps the read idle until HR types. */
export function useEmployeeLookup(query: QueryAnnouncementEmployeeLookupDTO | null) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = announcementQueries.employeeLookup(user?.id ?? "", query ?? {});
  return useQuery({ ...options, queryFn: query && user && has(PERMISSIONS.announcement.manage) ? options.queryFn : skipToken });
}

/** The Settings defaults of the create form. */
export function useAnnouncementFormConfig() {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = announcementQueries.formConfig(user?.id ?? "");
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.announcement.manage) ? options.queryFn : skipToken });
}
