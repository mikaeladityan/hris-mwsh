import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { getValidated } from "../../../../lib/validator.js";
import { logActivity } from "../../../../lib/activity-logger.js";
import * as DivisionService from "./division.service.js";
import type { RequestUser } from "../../../../types/index.js";
import type {
    ChangeVisibilityQueryDTO,
    ParamDivisionDTO,
    QueryDivisionDTO,
    RequestDivisionDTO,
} from "./division.schema.js";

export async function listDivisionsHandler(c: Context) {
    const query = getValidated<QueryDivisionDTO>(c, "query");
    const user = c.get("user") as RequestUser;
    return sendSuccess(c, await DivisionService.listDivisions(query, user));
}

export async function getDivisionTreeHandler(c: Context) {
    return sendSuccess(c, await DivisionService.getDivisionTree());
}

export async function getDivisionHandler(c: Context) {
    const { id } = getValidated<ParamDivisionDTO>(c, "param");
    return sendSuccess(c, await DivisionService.getDivision(id));
}

export async function createDivisionHandler(c: Context) {
    const body = getValidated<RequestDivisionDTO>(c, "json");
    const result = await DivisionService.createDivision(body);
    await logActivity(c, "CREATE", `Divisi "${result.name}" dibuat${result.parent_id ? ` di bawah ${result.parent_id}` : ""}`);
    return sendSuccess(c, result, 201);
}

export async function updateDivisionHandler(c: Context) {
    const { id } = getValidated<ParamDivisionDTO>(c, "param");
    const body = getValidated<Partial<RequestDivisionDTO>>(c, "json");
    const result = await DivisionService.updateDivision(id, body);
    await logActivity(c, "UPDATE", `Divisi "${result.name}" diperbarui (induk: ${result.parent_id ?? "puncak"})`);
    return sendSuccess(c, result);
}

export async function changeVisibilitiesDivisionHandler(c: Context) {
    const { id } = getValidated<ParamDivisionDTO>(c, "param");
    const { action } = getValidated<ChangeVisibilityQueryDTO>(c, "query");
    const result = await DivisionService.changeVisibilitiesDivision(id, action);
    await logActivity(
        c,
        action === "hide" ? "DELETE" : "UPDATE",
        action === "hide" ? `Divisi "${result.name}" disembunyikan` : `Divisi "${result.name}" ditampilkan kembali`,
    );
    return sendSuccess(c, {
        message: action === "hide" ? "Divisi berhasil disembunyikan" : "Divisi berhasil ditampilkan kembali",
    });
}

export async function hardDeleteDivisionHandler(c: Context) {
    const { id } = getValidated<ParamDivisionDTO>(c, "param");
    const deleted = await DivisionService.hardDeleteDivision(id);
    await logActivity(c, "DELETE", `Divisi "${deleted.name}" dihapus permanen`);
    return sendSuccess(c, { message: "Divisi berhasil dihapus permanen" });
}
