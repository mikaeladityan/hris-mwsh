import { z } from "zod";
import { apiFetch } from "@/lib/api";
import {
    ResponsePositionSchema,
    type QueryPositionDTO,
    type RequestPositionDTO,
    type RequestPositionOrderDTO,
    type ResponsePositionDTO,
} from "@hris/shared/rbac/position/position.schema";
import { parseRbacResponse } from "../rbac-response";

const BASE = "/rbac/positions";
// FE-only list wrapper: GET /rbac/positions returns every Position sorted by rank (no pagination).
const ListSchema = z.array(ResponsePositionSchema);

export const list = async (params: QueryPositionDTO = {}): Promise<ResponsePositionDTO[]> =>
    parseRbacResponse(ListSchema, await apiFetch<unknown>(BASE, {
        searchParams: { include_system: params.include_system, search: params.search },
    }));

export const create = async (body: RequestPositionDTO): Promise<ResponsePositionDTO> =>
    parseRbacResponse(ResponsePositionSchema, await apiFetch<unknown>(BASE, { method: "POST", json: body }));

export const update = async (id: string, body: Partial<RequestPositionDTO>): Promise<ResponsePositionDTO> =>
    parseRbacResponse(ResponsePositionSchema, await apiFetch<unknown>(`${BASE}/${id}`, { method: "PATCH", json: body }));

// PUT /order — `ids` must equal the current non-system Position set, else 409 POSITION_ORDER_STALE.
export const saveOrder = async (body: RequestPositionOrderDTO): Promise<void> => {
    await apiFetch<unknown>(`${BASE}/order`, { method: "PUT", json: body });
};

export const remove = (id: string): Promise<{ message: string }> =>
    apiFetch(`${BASE}/${id}`, { method: "DELETE" });
