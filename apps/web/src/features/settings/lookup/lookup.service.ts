import { unwrapBff } from "@/lib/bff-result";
import type {
    QuerySettingsLookupCompanyDTO,
    QuerySettingsLookupLocationDTO,
    QuerySettingsLookupReferenceItemDTO,
    ResponseSettingsLookupListDTO,
} from "@/lib/contract-types";
import { lookupCompanyListFn, lookupLocationListFn, lookupReferenceItemListFn } from "./lookup.functions";

// No permission key: any active session. The API leaves out rows outside the company scope (BR32).
export const companies = async (query: QuerySettingsLookupCompanyDTO): Promise<ResponseSettingsLookupListDTO> =>
    unwrapBff(await lookupCompanyListFn({ data: { query } }));

export const locations = async (query: QuerySettingsLookupLocationDTO): Promise<ResponseSettingsLookupListDTO> =>
    unwrapBff(await lookupLocationListFn({ data: { query } }));

export const referenceItems = async (
    kind: string,
    query: QuerySettingsLookupReferenceItemDTO,
): Promise<ResponseSettingsLookupListDTO> =>
    unwrapBff(await lookupReferenceItemListFn({ data: { params: { kind }, query } }));
