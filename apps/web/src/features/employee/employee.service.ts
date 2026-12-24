import { unwrapBff } from "@/lib/bff-result";
import { toEmployeeQuery, type QueryEmployeeDTO } from "@hris/shared/employee/employee-query.schema";
import type { AccountLinkBulkResult, AccountLinkIssued } from "@/lib/account-link";
import type { ApiInput } from "@/lib/bff-input";
import type {
    RequestAccountLinkIssueDTO,
    RequestEmployeeAccountEmailDTO,
    RequestEmployeeCreateDTO,
    RequestEmployeeStatusChangeDTO,
    RequestEmployeeUpdateDTO,
    ResponseAccountLinkPreviewDTO,
    ResponseEmployeeDTO,
    ResponseEmployeeFormConfigDTO,
    ResponseEmployeeListDTO,
    ResponseEmployeeSelectionDTO,
    ResponseEmployeeSensitiveDTO,
    ResponseEmployeeStatusHistoryDTO,
    ResponseOkDTO,
} from "@/lib/contract-types";
import {
    employeeAccountLinkBulkFn,
    employeeAccountLinkIssueFn,
    employeeAccountLinkPreviewFn,
    employeeAccountLinkVoidFn,
    employeeChangeStatusFn,
    employeeCreateFn,
    employeeDetailFn,
    employeeFormConfigFn,
    employeeListFn,
    employeeReactivateAccountFn,
    employeeSelectionFn,
    employeeSensitiveFn,
    employeeSetAccountEmailFn,
    employeeStatusHistoryFn,
    employeeUpdateFn,
} from "./employee.functions";

export const list = async (params: QueryEmployeeDTO = {}): Promise<ResponseEmployeeListDTO> =>
    unwrapBff(await employeeListFn({ data: { query: toEmployeeQuery(params) } }));

export const detail = async (id: string): Promise<ResponseEmployeeDTO> =>
    unwrapBff(await employeeDetailFn({ data: { params: { id } } }));

export const statusHistory = async (id: string): Promise<ResponseEmployeeStatusHistoryDTO> =>
    unwrapBff(await employeeStatusHistoryFn({ data: { params: { id } } }));

export const formConfig = async (): Promise<ResponseEmployeeFormConfigDTO> => unwrapBff(await employeeFormConfigFn({ data: {} }));

export const create = async (body: RequestEmployeeCreateDTO): Promise<ResponseEmployeeDTO> =>
    unwrapBff(await employeeCreateFn({ data: { body } }));

export const update = async (id: string, body: RequestEmployeeUpdateDTO): Promise<ResponseEmployeeDTO> =>
    unwrapBff(await employeeUpdateFn({ data: { params: { id }, body } }));

/** Enable again an account that the password deadline disabled (BR39). No body. */
export const reactivateAccount = async (id: string): Promise<ResponseOkDTO> =>
    unwrapBff(await employeeReactivateAccountFn({ data: { params: { id } } }));

/** Reveal the NIK and the addresses (BR44). The API writes one activity line per call; the caller never caches the reply. */
export const sensitive = async (id: string): Promise<ResponseEmployeeSensitiveDTO> =>
    unwrapBff(await employeeSensitiveFn({ data: { params: { id } } }));

/** Set the login email of a placeholder account (BR56). The API revokes the sessions of the account. */
export const setAccountEmail = async (id: string, body: RequestEmployeeAccountEmailDTO): Promise<ResponseEmployeeDTO> =>
    unwrapBff(await employeeSetAccountEmailFn({ data: { params: { id }, body } }));

// ── Account links (AA-BR13). The link text comes from the BFF; the browser keeps it in component state only. ──

/**
 * Make or replace the link of an employee account. There is no idempotency key: a replay cannot return the same secret
 * (flow.md → Why an issue is not replay-safe). `replace_link_id` is the id of a state that the user confirmed, or absent.
 */
export const issueAccountLink = async (id: string, body: RequestAccountLinkIssueDTO = {}): Promise<AccountLinkIssued> =>
    unwrapBff(
        await employeeAccountLinkIssueFn({
            data: { params: { id }, ...(body.replace_link_id ? { body: { replace_link_id: body.replace_link_id } } : {}) },
        }),
    );

/** Void the live link. `linkId` is the id of the link that the user saw and confirmed (AA-AC8). */
export const voidAccountLink = async (id: string, linkId: string): Promise<ResponseOkDTO> =>
    unwrapBff(await employeeAccountLinkVoidFn({ data: { params: { id }, query: { link_id: linkId } } }));

/** One run for at most 200 ids. A reply holds links, so the caller keeps it in memory only (AA-BR15). */
export const bulkAccountLinks = async (employeeIds: string[]): Promise<AccountLinkBulkResult> =>
    unwrapBff(await employeeAccountLinkBulkFn({ data: { body: { employee_ids: employeeIds } } }));

/** How many of the exact ids can get a link. Advisory: the run decides again (AA-AC38). */
export const previewAccountLinks = async (employeeIds: string[]): Promise<ResponseAccountLinkPreviewDTO> =>
    unwrapBff(await employeeAccountLinkPreviewFn({ data: { body: { employee_ids: employeeIds } } }));

/**
 * The ids that match the list filters, at most 200, for "Pilih semua hasil filter" (AA-AC19). `query` holds the filters
 * and the sort of the list, without the paging.
 */
export const selection = async (
    query: NonNullable<ApiInput<"/api/app/employee/employees/selection", "get">["query"]>,
): Promise<ResponseEmployeeSelectionDTO> =>
    unwrapBff(await employeeSelectionFn({ data: { query } }));

export const changeStatus =async (id: string, body: RequestEmployeeStatusChangeDTO): Promise<ResponseEmployeeDTO> =>
    unwrapBff(await employeeChangeStatusFn({ data: { params: { id }, body } }));
