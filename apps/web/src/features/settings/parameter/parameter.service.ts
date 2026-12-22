import { unwrapBff } from "@/lib/bff-result";
import type {
    QuerySettingsHistoryDTO,
    QuerySettingsImpactDTO,
    QuerySettingsParameterDTO,
    QuerySettingsVersionDTO,
    RequestSettingsVersionCancelDTO,
    RequestSettingsVersionDTO,
    ResponseSettingsChangeDTO,
    ResponseSettingsHistoryListDTO,
    ResponseSettingsImpactDTO,
    ResponseSettingsParameterDetailDTO,
    ResponseSettingsParameterListDTO,
    ResponseSettingsVersionDTO,
    ResponseSettingsVersionListDTO,
} from "@/lib/contract-types";
import {
    parameterDetailFn,
    parameterHistoryListFn,
    parameterImpactFn,
    parameterListFn,
    parameterVersionCancelFn,
    parameterVersionCreateFn,
    parameterVersionListFn,
    parameterVersionUpdateFn,
} from "./parameter.functions";

// Gate `settings:read` for reads, `settings:manage` for writes and the impact preview.
export const list = async (query: QuerySettingsParameterDTO): Promise<ResponseSettingsParameterListDTO> =>
    unwrapBff(await parameterListFn({ data: { query } }));

export const detail = async (key: string): Promise<ResponseSettingsParameterDetailDTO> =>
    unwrapBff(await parameterDetailFn({ data: { params: { key } } }));

export const listVersions = async (key: string, query: QuerySettingsVersionDTO): Promise<ResponseSettingsVersionListDTO> =>
    unwrapBff(await parameterVersionListFn({ data: { params: { key }, query } }));

// A write answers 201 with the version, or 202 with a pending change when the entry is sensitive.
// The BFF returns the `data` of the envelope only, so the caller tells them apart by shape (`isSettingsChange`).
export const createVersion = async (
    key: string,
    body: RequestSettingsVersionDTO,
): Promise<ResponseSettingsVersionDTO | ResponseSettingsChangeDTO> =>
    unwrapBff(await parameterVersionCreateFn({ data: { params: { key }, body } }));

export const updateVersion = async (
    key: string,
    versionId: string,
    body: RequestSettingsVersionDTO,
): Promise<ResponseSettingsVersionDTO | ResponseSettingsChangeDTO> =>
    unwrapBff(await parameterVersionUpdateFn({ data: { params: { key, versionId }, body } }));

export const cancelVersion = async (
    key: string,
    versionId: string,
    body: RequestSettingsVersionCancelDTO,
): Promise<ResponseSettingsVersionDTO | ResponseSettingsChangeDTO> =>
    unwrapBff(await parameterVersionCancelFn({ data: { params: { key, versionId }, body } }));

export const impact = async (key: string, query: QuerySettingsImpactDTO): Promise<ResponseSettingsImpactDTO> =>
    unwrapBff(await parameterImpactFn({ data: { params: { key }, query } }));

export const listHistory = async (query: QuerySettingsHistoryDTO): Promise<ResponseSettingsHistoryListDTO> =>
    unwrapBff(await parameterHistoryListFn({ data: { query } }));
