import { apiFetch } from "@/lib/api";
import {
    ResponseActAsGrantSchema,
    type RequestActAsGrantDTO,
    type ResponseActAsGrantDTO,
} from "@hris/shared/user/act-as-grant.schema";

const BASE = "/users";

export const get = async (accountId: string): Promise<ResponseActAsGrantDTO> =>
    ResponseActAsGrantSchema.parse(await apiFetch<unknown>(`${BASE}/${accountId}/act-as-grant`));

export const save = async (accountId: string, body: RequestActAsGrantDTO): Promise<ResponseActAsGrantDTO> =>
    ResponseActAsGrantSchema.parse(
        await apiFetch<unknown>(`${BASE}/${accountId}/act-as-grant`, { method: "PUT", json: body }),
    );

export const revoke = async (accountId: string): Promise<void> => {
    await apiFetch<unknown>(`${BASE}/${accountId}/act-as-grant`, { method: "DELETE" });
};
