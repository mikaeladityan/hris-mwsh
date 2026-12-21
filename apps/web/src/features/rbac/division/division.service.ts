import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryDivisionDTO,
    RequestDivisionDTO,
    ResponseDivisionDTO,
    ResponseDivisionListDTO,
    ResponseDivisionTreeNodeDTO,
} from "@/lib/contract-types";
import {
    divisionChangeVisibilityFn,
    divisionCreateFn,
    divisionHardDeleteFn,
    divisionListFn,
    divisionTreeFn,
    divisionUpdateFn,
} from "./division.functions";

export const list = async (params: QueryDivisionDTO = {}): Promise<ResponseDivisionListDTO> =>
    unwrapBff(await divisionListFn({
        data: {
            query: { page: params.page, take: params.take, search: params.search, parent_id: params.parent_id, visibility: params.visibility },
        },
    }));

// The tree endpoint returns the active root nodes.
export const tree = async (): Promise<ResponseDivisionTreeNodeDTO[]> =>
    unwrapBff(await divisionTreeFn({ data: {} }));

export const create = async (body: RequestDivisionDTO): Promise<ResponseDivisionDTO> =>
    unwrapBff(await divisionCreateFn({ data: { body } }));

export const update = async (id: string, body: Partial<RequestDivisionDTO>): Promise<ResponseDivisionDTO> =>
    unwrapBff(await divisionUpdateFn({ data: { params: { id }, body } }));

// hide = soft-delete, show = restore. BE 409s on a no-op or when the Division still has children or accounts.
export const changeVisibility = async (id: string, action: "hide" | "show"): Promise<{ message: string }> =>
    unwrapBff(await divisionChangeVisibilityFn({ data: { params: { id }, query: { action } } }));

export const hardDelete = async (id: string): Promise<{ message: string }> =>
    unwrapBff(await divisionHardDeleteFn({ data: { params: { id } } }));
