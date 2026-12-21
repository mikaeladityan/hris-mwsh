import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryPositionDTO,
    RequestPositionDTO,
    RequestPositionOrderDTO,
    ResponsePositionDTO,
} from "@/lib/contract-types";
import {
    positionCreateFn,
    positionListFn,
    positionRemoveFn,
    positionSaveOrderFn,
    positionUpdateFn,
} from "./position.functions";

// GET /rbac/positions returns every Position sorted by rank (no pagination).
export const list = async (params: QueryPositionDTO = {}): Promise<ResponsePositionDTO[]> =>
    unwrapBff(await positionListFn({
        data: { query: { include_system: params.include_system, search: params.search } },
    }));

export const create = async (body: RequestPositionDTO): Promise<ResponsePositionDTO> =>
    unwrapBff(await positionCreateFn({ data: { body } }));

export const update = async (id: string, body: Partial<RequestPositionDTO>): Promise<ResponsePositionDTO> =>
    unwrapBff(await positionUpdateFn({ data: { params: { id }, body } }));

// PUT /order — `ids` must equal the current non-system Position set, else 409 POSITION_ORDER_STALE.
export const saveOrder = async (body: RequestPositionOrderDTO): Promise<void> => {
    unwrapBff(await positionSaveOrderFn({ data: { body } }));
};

export const remove = async (id: string): Promise<{ message: string }> =>
    unwrapBff(await positionRemoveFn({ data: { params: { id } } }));
