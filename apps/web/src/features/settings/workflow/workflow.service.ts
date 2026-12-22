import { unwrapBff } from "@/lib/bff-result";
import type {
    QuerySettingsWorkflowDTO,
    QuerySettingsWorkflowVersionDTO,
    RequestSettingsWorkflowVersionDTO,
    ResponseSettingsChangeDTO,
    ResponseSettingsWorkflowDetailDTO,
    ResponseSettingsWorkflowListDTO,
    ResponseSettingsWorkflowVersionDetailDTO,
    ResponseSettingsWorkflowVersionListDTO,
} from "@/lib/contract-types";
import {
    workflowDetailFn,
    workflowListFn,
    workflowVersionCreateFn,
    workflowVersionDetailFn,
    workflowVersionListFn,
} from "./workflow.functions";

// Gate `settings:read` for reads, `settings:manage` for a new version.
export const list = async (query: QuerySettingsWorkflowDTO): Promise<ResponseSettingsWorkflowListDTO> =>
    unwrapBff(await workflowListFn({ data: { query } }));

export const detail = async (key: string): Promise<ResponseSettingsWorkflowDetailDTO> =>
    unwrapBff(await workflowDetailFn({ data: { params: { key } } }));

export const listVersions = async (
    key: string,
    query: QuerySettingsWorkflowVersionDTO,
): Promise<ResponseSettingsWorkflowVersionListDTO> =>
    unwrapBff(await workflowVersionListFn({ data: { params: { key }, query } }));

export const versionDetail = async (key: string, versionId: string): Promise<ResponseSettingsWorkflowVersionDetailDTO> =>
    unwrapBff(await workflowVersionDetailFn({ data: { params: { key, versionId } } }));

// Always answers 202 with a pending change (Q28).
export const createVersion = async (
    key: string,
    body: RequestSettingsWorkflowVersionDTO,
): Promise<ResponseSettingsChangeDTO> => unwrapBff(await workflowVersionCreateFn({ data: { params: { key }, body } }));
