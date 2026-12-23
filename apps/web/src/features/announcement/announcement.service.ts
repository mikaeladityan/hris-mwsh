import { unwrapBff } from "@/lib/bff-result";
import {
  toAnnouncementQuery,
  toRecipientsQuery,
  type QueryAnnouncementDetailDTO,
  type QueryAnnouncementDTO,
} from "@hris/shared/announcement/announcement-query.schema";
import type {
  QueryAnnouncementAudienceCountDTO,
  QueryAnnouncementEmployeeLookupDTO,
  RequestAnnouncementArchiveDTO,
  RequestAnnouncementCreateDTO,
  RequestAnnouncementExpireDTO,
  RequestAnnouncementPublishDTO,
  RequestAnnouncementScheduleDTO,
  RequestAnnouncementUpdateDTO,
  ResponseAnnouncementAudienceCountDTO,
  ResponseAnnouncementDTO,
  ResponseAnnouncementEmployeeLookupDTO,
  ResponseAnnouncementFormConfigDTO,
  ResponseAnnouncementListDTO,
  ResponseAnnouncementRecipientListDTO,
  ResponseAnnouncementVersionDTO,
} from "@/lib/contract-types";
import {
  announcementArchiveFn,
  announcementAudienceCountFn,
  announcementCancelScheduleFn,
  announcementCreateCorrectionFn,
  announcementCreateFn,
  announcementDeleteVersionFn,
  announcementDetailFn,
  announcementEmployeeLookupFn,
  announcementExpireFn,
  announcementFormConfigFn,
  announcementListFn,
  announcementPublishFn,
  announcementRecipientsFn,
  announcementScheduleFn,
  announcementUpdateVersionFn,
  announcementVersionFn,
} from "./announcement.functions";

// ── Reads ─────────────────────────────────────────────────────────────────────
export const list = async (params: QueryAnnouncementDTO = {}): Promise<ResponseAnnouncementListDTO> =>
  unwrapBff(await announcementListFn({ data: { query: toAnnouncementQuery(params) } }));

export const detail = async (id: string): Promise<ResponseAnnouncementDTO> =>
  unwrapBff(await announcementDetailFn({ data: { params: { id } } }));

export const version = async (id: string, number: number): Promise<ResponseAnnouncementVersionDTO> =>
  unwrapBff(await announcementVersionFn({ data: { params: { id, number } } }));

/** The recipients of one version. The detail URL state holds the filter and the page (`ack_*`). */
export const recipients = async (
  id: string,
  number: number,
  state: QueryAnnouncementDetailDTO = {},
): Promise<ResponseAnnouncementRecipientListDTO> =>
  unwrapBff(await announcementRecipientsFn({ data: { params: { id, number }, query: toRecipientsQuery(state) } }));

export const audienceCount = async (
  query: QueryAnnouncementAudienceCountDTO,
): Promise<ResponseAnnouncementAudienceCountDTO> => unwrapBff(await announcementAudienceCountFn({ data: { query } }));

export const employeeLookup = async (
  query: QueryAnnouncementEmployeeLookupDTO,
): Promise<ResponseAnnouncementEmployeeLookupDTO> => unwrapBff(await announcementEmployeeLookupFn({ data: { query } }));

export const formConfig = async (): Promise<ResponseAnnouncementFormConfigDTO> =>
  unwrapBff(await announcementFormConfigFn({ data: {} }));

// ── Writes ────────────────────────────────────────────────────────────────────
export const create = async (body: RequestAnnouncementCreateDTO): Promise<ResponseAnnouncementDTO> =>
  unwrapBff(await announcementCreateFn({ data: { body } }));

export const updateVersion = async (
  id: string,
  number: number,
  body: RequestAnnouncementUpdateDTO,
): Promise<ResponseAnnouncementVersionDTO> =>
  unwrapBff(await announcementUpdateVersionFn({ data: { params: { id, number }, body } }));

export const deleteVersion = async (id: string, number: number): Promise<void> => {
  unwrapBff(await announcementDeleteVersionFn({ data: { params: { id, number } } }));
};

export const createCorrection = async (id: string): Promise<ResponseAnnouncementVersionDTO> =>
  unwrapBff(await announcementCreateCorrectionFn({ data: { params: { id } } }));

export const publish = async (
  id: string,
  number: number,
  body: RequestAnnouncementPublishDTO,
): Promise<ResponseAnnouncementVersionDTO> =>
  unwrapBff(await announcementPublishFn({ data: { params: { id, number }, body } }));

export const schedule = async (
  id: string,
  number: number,
  body: RequestAnnouncementScheduleDTO,
): Promise<ResponseAnnouncementVersionDTO> =>
  unwrapBff(await announcementScheduleFn({ data: { params: { id, number }, body } }));

export const cancelSchedule = async (id: string, number: number): Promise<ResponseAnnouncementVersionDTO> =>
  unwrapBff(await announcementCancelScheduleFn({ data: { params: { id, number } } }));

export const expire = async (
  id: string,
  number: number,
  body: RequestAnnouncementExpireDTO,
): Promise<ResponseAnnouncementVersionDTO> =>
  unwrapBff(await announcementExpireFn({ data: { params: { id, number }, body } }));

export const archive = async (
  id: string,
  number: number,
  body: RequestAnnouncementArchiveDTO,
): Promise<ResponseAnnouncementVersionDTO> =>
  unwrapBff(await announcementArchiveFn({ data: { params: { id, number }, body } }));
