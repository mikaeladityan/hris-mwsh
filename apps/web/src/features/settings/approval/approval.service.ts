import { unwrapBff } from "@/lib/bff-result";
import type {
    QuerySettingsChangeDTO,
    RequestSettingsChangeApproveDTO,
    RequestSettingsChangeRejectDTO,
    ResponseSettingsChangeDetailDTO,
    ResponseSettingsChangeListDTO,
} from "@/lib/contract-types";
import { approvalApproveFn, approvalDetailFn, approvalListFn, approvalRejectFn } from "./approval.functions";

// Gate `settings:read` for reads; `settings:approve` for approve and reject. The API refuses both during act-as.
export const list = async (query: QuerySettingsChangeDTO): Promise<ResponseSettingsChangeListDTO> =>
    unwrapBff(await approvalListFn({ data: { query } }));

export const detail = async (changeId: string): Promise<ResponseSettingsChangeDetailDTO> =>
    unwrapBff(await approvalDetailFn({ data: { params: { changeId } } }));

// 401 = wrong password (the session stays), 429 = password limiter, 409 = already decided or expired.
export const approve = async (
    changeId: string,
    body: RequestSettingsChangeApproveDTO,
): Promise<ResponseSettingsChangeDetailDTO> => unwrapBff(await approvalApproveFn({ data: { params: { changeId }, body } }));

export const reject = async (
    changeId: string,
    body: RequestSettingsChangeRejectDTO,
): Promise<ResponseSettingsChangeDetailDTO> => unwrapBff(await approvalRejectFn({ data: { params: { changeId }, body } }));
