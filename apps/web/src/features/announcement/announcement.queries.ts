import { queryOptions } from "@tanstack/react-query";
import type { QueryAnnouncementDetailDTO, QueryAnnouncementDTO } from "@hris/shared/announcement/announcement-query.schema";
import type { QueryAnnouncementAudienceCountDTO, QueryAnnouncementEmployeeLookupDTO } from "@/lib/contract-types";
import * as announcementService from "./announcement.service";

export const ANNOUNCEMENT_KEY = ["announcement"] as const;

/** The list, the recipient list, and the version history stay fresh for 30 s (`announcement/ui.md` → List loading mode). */
export const ANNOUNCEMENT_STALE_TIME = 30_000;
/** The page size of the HR list and of the recipient list: paged, 25 per page. */
export const ANNOUNCEMENT_PAGE_SIZE = 25;

// Every read is company-scoped (BR24): the key carries the signed-in account id, so a cache never crosses accounts (FS02).
export const announcementQueries = {
  list: (accountScope: string, params: QueryAnnouncementDTO = {}) =>
    queryOptions({
      queryKey: [...ANNOUNCEMENT_KEY, accountScope, "list", params] as const,
      queryFn: () => announcementService.list({ ...params, take: params.take ?? ANNOUNCEMENT_PAGE_SIZE }),
      staleTime: ANNOUNCEMENT_STALE_TIME,
    }),
  /** The detail holds the whole version history: full, no paging. */
  detail: (accountScope: string, id: string) =>
    queryOptions({
      queryKey: [...ANNOUNCEMENT_KEY, accountScope, "detail", id] as const,
      queryFn: () => announcementService.detail(id),
      staleTime: ANNOUNCEMENT_STALE_TIME,
    }),
  version: (accountScope: string, id: string, number: number) =>
    queryOptions({
      queryKey: [...ANNOUNCEMENT_KEY, accountScope, "version", id, number] as const,
      queryFn: () => announcementService.version(id, number),
      staleTime: ANNOUNCEMENT_STALE_TIME,
    }),
  recipients: (accountScope: string, id: string, number: number, state: QueryAnnouncementDetailDTO = {}) =>
    queryOptions({
      queryKey: [...ANNOUNCEMENT_KEY, accountScope, "recipients", id, number, state] as const,
      queryFn: () =>
        announcementService.recipients(id, number, { ...state, ack_take: state.ack_take ?? ANNOUNCEMENT_PAGE_SIZE }),
      staleTime: ANNOUNCEMENT_STALE_TIME,
    }),
  /** The helper "Jumlah penerima hari ini" must show today's number, so it never reuses an old answer. */
  audienceCount: (accountScope: string, query: QueryAnnouncementAudienceCountDTO) =>
    queryOptions({
      queryKey: [...ANNOUNCEMENT_KEY, accountScope, "audience-count", query] as const,
      queryFn: () => announcementService.audienceCount(query),
      staleTime: 0,
    }),
  employeeLookup: (accountScope: string, query: QueryAnnouncementEmployeeLookupDTO) =>
    queryOptions({
      queryKey: [...ANNOUNCEMENT_KEY, accountScope, "employee-lookup", query] as const,
      queryFn: () => announcementService.employeeLookup(query),
      staleTime: ANNOUNCEMENT_STALE_TIME,
    }),
  /** The Settings defaults change rarely; the form re-reads them when it opens after the stale time. */
  formConfig: (accountScope: string) =>
    queryOptions({
      queryKey: [...ANNOUNCEMENT_KEY, accountScope, "form-config"] as const,
      queryFn: announcementService.formConfig,
      staleTime: ANNOUNCEMENT_STALE_TIME,
    }),
};
