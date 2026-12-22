import { unwrapBff } from "@/lib/bff-result";
import type {
    QuerySettingsCompanyDTO,
    QuerySettingsLocationDTO,
    QuerySettingsReferenceItemDTO,
    RequestSettingsCompanyCreateDTO,
    RequestSettingsCompanyUpdateDTO,
    RequestSettingsLocationCreateDTO,
    RequestSettingsLocationUpdateDTO,
    RequestSettingsReferenceItemCreateDTO,
    RequestSettingsReferenceItemUpdateDTO,
    ResponseSettingsCompanyDTO,
    ResponseSettingsCompanyListDTO,
    ResponseSettingsLocationDTO,
    ResponseSettingsLocationListDTO,
    ResponseSettingsReferenceItemDTO,
    ResponseSettingsReferenceItemListDTO,
} from "@/lib/contract-types";
import {
    companyCreateFn,
    companyDeleteFn,
    companyListFn,
    companyUpdateFn,
    locationCreateFn,
    locationDeleteFn,
    locationListFn,
    locationUpdateFn,
    referenceItemCreateFn,
    referenceItemDeleteFn,
    referenceItemListFn,
    referenceItemUpdateFn,
} from "./master-data.functions";

// Gate `master-data:manage`. Create and delete of a company also need `company:access:all` (service check).
// A `code` is not editable after create.

// ── Companies ──
export const listCompanies = async (query: QuerySettingsCompanyDTO): Promise<ResponseSettingsCompanyListDTO> =>
    unwrapBff(await companyListFn({ data: { query } }));

export const createCompany = async (body: RequestSettingsCompanyCreateDTO): Promise<ResponseSettingsCompanyDTO> =>
    unwrapBff(await companyCreateFn({ data: { body } }));

export const updateCompany = async (
    id: string,
    body: RequestSettingsCompanyUpdateDTO,
): Promise<ResponseSettingsCompanyDTO> => unwrapBff(await companyUpdateFn({ data: { params: { id }, body } }));

// 204: no body. 409 when the company is in use.
export const removeCompany = async (id: string): Promise<void> => {
    unwrapBff(await companyDeleteFn({ data: { params: { id } } }));
};

// ── Locations ──
export const listLocations = async (query: QuerySettingsLocationDTO): Promise<ResponseSettingsLocationListDTO> =>
    unwrapBff(await locationListFn({ data: { query } }));

export const createLocation = async (body: RequestSettingsLocationCreateDTO): Promise<ResponseSettingsLocationDTO> =>
    unwrapBff(await locationCreateFn({ data: { body } }));

export const updateLocation = async (
    id: string,
    body: RequestSettingsLocationUpdateDTO,
): Promise<ResponseSettingsLocationDTO> => unwrapBff(await locationUpdateFn({ data: { params: { id }, body } }));

export const removeLocation = async (id: string): Promise<void> => {
    unwrapBff(await locationDeleteFn({ data: { params: { id } } }));
};

// ── Reference list items (`kind`: location_type, employee_type) ──
export const listItems = async (
    kind: string,
    query: QuerySettingsReferenceItemDTO,
): Promise<ResponseSettingsReferenceItemListDTO> =>
    unwrapBff(await referenceItemListFn({ data: { params: { kind }, query } }));

export const createItem = async (
    kind: string,
    body: RequestSettingsReferenceItemCreateDTO,
): Promise<ResponseSettingsReferenceItemDTO> => unwrapBff(await referenceItemCreateFn({ data: { params: { kind }, body } }));

export const updateItem = async (
    kind: string,
    id: string,
    body: RequestSettingsReferenceItemUpdateDTO,
): Promise<ResponseSettingsReferenceItemDTO> =>
    unwrapBff(await referenceItemUpdateFn({ data: { params: { kind, id }, body } }));

export const removeItem = async (kind: string, id: string): Promise<void> => {
    unwrapBff(await referenceItemDeleteFn({ data: { params: { kind, id } } }));
};
