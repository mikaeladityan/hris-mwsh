import { unwrapBff } from "@/lib/bff-result";
import type {
    QuerySettingsTemplateDTO,
    QuerySettingsTemplateVersionDTO,
    RequestSettingsTemplateVersionDTO,
    ResponseSettingsChangeDTO,
    ResponseSettingsTemplateDetailDTO,
    ResponseSettingsTemplateListDTO,
    ResponseSettingsTemplateVersionListDTO,
} from "@/lib/contract-types";
import { templateDetailFn, templateListFn, templateVersionCreateFn, templateVersionListFn } from "./template.functions";

// Gate `settings:read` for reads, `settings:manage` for a new version.
export const list = async (query: QuerySettingsTemplateDTO): Promise<ResponseSettingsTemplateListDTO> =>
    unwrapBff(await templateListFn({ data: { query } }));

export const detail = async (key: string): Promise<ResponseSettingsTemplateDetailDTO> =>
    unwrapBff(await templateDetailFn({ data: { params: { key } } }));

export const listVersions = async (
    key: string,
    query: QuerySettingsTemplateVersionDTO,
): Promise<ResponseSettingsTemplateVersionListDTO> =>
    unwrapBff(await templateVersionListFn({ data: { params: { key }, query } }));

// Always answers 202 with a pending change (Q28). 422 names `body` for an unknown placeholder.
export const createVersion = async (
    key: string,
    body: RequestSettingsTemplateVersionDTO,
): Promise<ResponseSettingsChangeDTO> => unwrapBff(await templateVersionCreateFn({ data: { params: { key }, body } }));
