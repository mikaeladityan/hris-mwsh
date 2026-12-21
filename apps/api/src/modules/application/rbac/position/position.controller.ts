import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { getValidated } from "../../../../lib/validator.js";
import { logActivity } from "../../../../lib/activity-logger.js";
import * as PositionService from "./position.service.js";
import type {
    ParamPositionDTO,
    QueryPositionDTO,
    RequestPositionDTO,
    RequestPositionOrderDTO,
} from "./position.schema.js";

export async function listPositionsHandler(c: Context) {
    const query = getValidated<QueryPositionDTO>(c, "query");
    return sendSuccess(c, await PositionService.listPositions(query));
}

export async function createPositionHandler(c: Context) {
    const body = getValidated<RequestPositionDTO>(c, "json");
    const result = await PositionService.createPosition(body);
    await logActivity(c, "CREATE", `Posisi "${result.name}" dibuat (rank ${result.rank})`);
    return sendSuccess(c, result, 201);
}

export async function updatePositionHandler(c: Context) {
    const { id } = getValidated<ParamPositionDTO>(c, "param");
    const body = getValidated<Partial<RequestPositionDTO>>(c, "json");
    const result = await PositionService.updatePosition(id, body);
    await logActivity(c, "UPDATE", `Posisi "${result.name}" diperbarui (lintas divisi: ${result.is_cross_division ? "ya" : "tidak"})`);
    return sendSuccess(c, result);
}

export async function reorderPositionsHandler(c: Context) {
    const { ids } = getValidated<RequestPositionOrderDTO>(c, "json");
    const result = await PositionService.reorderPositions(ids);
    await logActivity(c, "UPDATE", `Urutan rank posisi diubah: ${result.map((p) => p.name).join(" > ")}`);
    return sendSuccess(c, result);
}

export async function deletePositionHandler(c: Context) {
    const { id } = getValidated<ParamPositionDTO>(c, "param");
    const deleted = await PositionService.deletePosition(id);
    await logActivity(c, "DELETE", `Posisi "${deleted.name}" dihapus`);
    return sendSuccess(c, { message: "Posisi berhasil dihapus" });
}
