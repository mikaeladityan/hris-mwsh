import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryOwnAnnouncementListDTO,
    RequestAnnouncementAcknowledgeDTO,
    ResponseAnnouncementAcknowledgementDTO,
    ResponseOwnAnnouncementDTO,
    ResponseOwnAnnouncementListDTO,
} from "@/lib/contract-types";
import { ownAnnouncementAcknowledgeFn, ownAnnouncementDetailFn, ownAnnouncementListFn } from "./announcement.functions";

/** `cursor` is the opaque `next_cursor` of the previous answer; `filter` is `pending` for the home card (BR29). */
export const list = async (
    params: Pick<QueryOwnAnnouncementListDTO, "cursor" | "take" | "filter"> = {},
): Promise<ResponseOwnAnnouncementListDTO> => unwrapBff(await ownAnnouncementListFn({ data: { query: params } }));

export const detail = async (id: string): Promise<ResponseOwnAnnouncementDTO> =>
    unwrapBff(await ownAnnouncementDetailFn({ data: { params: { id } } }));

// The body holds `version_id` and `content_hash` only: the API takes the employee from the token (BR17).
export const acknowledge = async (
    id: string,
    body: RequestAnnouncementAcknowledgeDTO,
): Promise<ResponseAnnouncementAcknowledgementDTO> =>
    unwrapBff(await ownAnnouncementAcknowledgeFn({ data: { params: { id }, body } }));
