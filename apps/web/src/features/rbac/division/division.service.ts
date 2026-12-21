import { z } from "zod";
import { unwrapBff } from "@/lib/bff-result";
import {
    ResponseDivisionListSchema,
    ResponseDivisionSchema,
    ResponseDivisionTreeNodeSchema,
    type QueryDivisionDTO,
    type RequestDivisionDTO,
    type ResponseDivisionDTO,
    type ResponseDivisionListDTO,
    type ResponseDivisionTreeNodeDTO,
} from "@hris/shared/rbac/division/division.schema";
import { parseRbacResponse } from "../rbac-response";
import {
    divisionChangeVisibilityFn,
    divisionCreateFn,
    divisionHardDeleteFn,
    divisionListFn,
    divisionTreeFn,
    divisionUpdateFn,
} from "./division.functions";

// FE-only list wrapper: the tree endpoint returns the active root nodes.
const TreeSchema = z.array(ResponseDivisionTreeNodeSchema);

export const list = async (params: QueryDivisionDTO = {}): Promise<ResponseDivisionListDTO> =>
    parseRbacResponse(ResponseDivisionListSchema, unwrapBff(await divisionListFn({
        data: {
            query: { page: params.page, take: params.take, search: params.search, parent_id: params.parent_id, visibility: params.visibility },
        },
    })));

export const tree = async (): Promise<ResponseDivisionTreeNodeDTO[]> =>
    parseRbacResponse(TreeSchema, unwrapBff(await divisionTreeFn({ data: {} })));

export const create = async (body: RequestDivisionDTO): Promise<ResponseDivisionDTO> =>
    parseRbacResponse(ResponseDivisionSchema, unwrapBff(await divisionCreateFn({ data: { body } })));

export const update = async (id: string, body: Partial<RequestDivisionDTO>): Promise<ResponseDivisionDTO> =>
    parseRbacResponse(ResponseDivisionSchema, unwrapBff(await divisionUpdateFn({ data: { params: { id }, body } })));

// hide = soft-delete, show = restore. BE 409s on a no-op or when the Division still has children or accounts.
export const changeVisibility = async (id: string, action: "hide" | "show"): Promise<{ message: string }> =>
    unwrapBff(await divisionChangeVisibilityFn({ data: { params: { id }, query: { action } } })) as { message: string };

export const hardDelete = async (id: string): Promise<{ message: string }> =>
    unwrapBff(await divisionHardDeleteFn({ data: { params: { id } } })) as { message: string };
