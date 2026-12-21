import { unwrapBff } from "@/lib/bff-result";
import { masterUserListFn } from "./user.functions";
import type { QueryMasterUserDTO, ResponseMasterUserDTO } from "./user.schema";

export interface MasterUserListResponse {
    items: ResponseMasterUserDTO[];
    total: number;
    page: number;
    take: number;
}

export const list = async (params?: QueryMasterUserDTO): Promise<MasterUserListResponse> =>
    unwrapBff(await masterUserListFn({ data: { query: params as never } })) as unknown as MasterUserListResponse;
