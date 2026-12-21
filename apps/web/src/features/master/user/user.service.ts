import { apiFetch } from "@/lib/api";
import type { QueryMasterUserDTO, ResponseMasterUserDTO } from "./user.schema";

const BASE = "/master/users";

export interface MasterUserListResponse {
    items: ResponseMasterUserDTO[];
    total: number;
    page: number;
    take: number;
}

export const list = (params?: QueryMasterUserDTO): Promise<MasterUserListResponse> =>
    apiFetch(BASE, { searchParams: params });
