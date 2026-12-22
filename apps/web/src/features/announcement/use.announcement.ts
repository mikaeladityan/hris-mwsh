import { skipToken, useQuery } from "@tanstack/react-query";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import type { QueryAnnouncementAudienceCountDTO, QueryAnnouncementEmployeeLookupDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import type { QueryAnnouncementDetailDTO, QueryAnnouncementDTO } from "@hris/shared/announcement/announcement-query.schema";
import { announcementQueries } from "./announcement.queries";

// ── READ ──────────────────────────────────────────────────────────────────────
// Each read waits for its key and for the signed-in account (L073). The API `RequirePerm` stays the authority.

/** The HR list `/announcement`. */
export function useAnnouncementList(params: QueryAnnouncementDTO) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = announcementQueries.list(user?.id ?? "", params);
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.announcement.read) ? options.queryFn : skipToken });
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
