import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryPrivacyNoticeVersionListDTO,
    RequestMePrivacyNoticeAcknowledgementDTO,
    RequestPrivacyNoticeRejectDTO,
    RequestPrivacyNoticeSubmitDTO,
    RequestPrivacyNoticeVersionCreateDTO,
    RequestPrivacyNoticeVersionUpdateDTO,
    ResponseMePrivacyNoticeAcknowledgementDTO,
    ResponseMePrivacyNoticeDTO,
    ResponsePrivacyNoticeVersionDTO,
    ResponsePrivacyNoticeVersionListDTO,
} from "@/lib/contract-types";
import {
    mePrivacyNoticeAcknowledgeFn,
    mePrivacyNoticeFn,
    privacyNoticeApproveFn,
    privacyNoticeCreateFn,
    privacyNoticeDeleteFn,
    privacyNoticeDetailFn,
    privacyNoticeListFn,
    privacyNoticeRejectFn,
    privacyNoticeSubmitFn,
    privacyNoticeUpdateFn,
} from "./privacy-notice.functions";

// One function per endpoint of `docs/modules/privacy-notice/api.md` (1 to 10). No try/catch: errors bubble to the hook (FD03).
export const list = async (params: QueryPrivacyNoticeVersionListDTO = {}): Promise<ResponsePrivacyNoticeVersionListDTO> =>
    unwrapBff(await privacyNoticeListFn({ data: { query: params } }));
export const create = async (body: RequestPrivacyNoticeVersionCreateDTO): Promise<ResponsePrivacyNoticeVersionDTO> =>
    unwrapBff(await privacyNoticeCreateFn({ data: { body } }));
export const detail = async (id: string): Promise<ResponsePrivacyNoticeVersionDTO> =>
    unwrapBff(await privacyNoticeDetailFn({ data: { params: { id } } }));
export const update = async (id: string, body: RequestPrivacyNoticeVersionUpdateDTO): Promise<ResponsePrivacyNoticeVersionDTO> =>
    unwrapBff(await privacyNoticeUpdateFn({ data: { params: { id }, body } }));
export const remove = async (id: string): Promise<null> => {
    unwrapBff(await privacyNoticeDeleteFn({ data: { params: { id } } }));
    return null;
};
export const submit = async (id: string, body: RequestPrivacyNoticeSubmitDTO): Promise<ResponsePrivacyNoticeVersionDTO> =>
    unwrapBff(await privacyNoticeSubmitFn({ data: { params: { id }, body } }));
export const approve = async (id: string): Promise<ResponsePrivacyNoticeVersionDTO> =>
    unwrapBff(await privacyNoticeApproveFn({ data: { params: { id } } }));
export const reject = async (id: string, body: RequestPrivacyNoticeRejectDTO): Promise<ResponsePrivacyNoticeVersionDTO> =>
    unwrapBff(await privacyNoticeRejectFn({ data: { params: { id }, body } }));
export const mine = async (): Promise<ResponseMePrivacyNoticeDTO> => unwrapBff(await mePrivacyNoticeFn({ data: {} }));
export const acknowledge = async (body: RequestMePrivacyNoticeAcknowledgementDTO): Promise<ResponseMePrivacyNoticeAcknowledgementDTO> =>
    unwrapBff(await mePrivacyNoticeAcknowledgeFn({ data: { body } }));
