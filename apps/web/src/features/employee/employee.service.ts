import { unwrapBff } from "@/lib/bff-result";
import { toEmployeeQuery, type QueryEmployeeDTO } from "@hris/shared/employee/employee-query.schema";
import type {
    RequestEmployeeAccountEmailDTO,
    RequestEmployeeCreateDTO,
    RequestEmployeeStatusChangeDTO,
    RequestEmployeeUpdateDTO,
    ResponseEmployeeDTO,
    ResponseEmployeeFormConfigDTO,
    ResponseEmployeeListDTO,
    ResponseEmployeeSensitiveDTO,
    ResponseEmployeeStatusHistoryDTO,
    ResponseOkDTO,
} from "@/lib/contract-types";
import {
    employeeChangeStatusFn,
    employeeCreateFn,
    employeeDetailFn,
    employeeFormConfigFn,
    employeeListFn,
    employeeReactivateAccountFn,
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

export const changeStatus =async (id: string, body: RequestEmployeeStatusChangeDTO): Promise<ResponseEmployeeDTO> =>
    unwrapBff(await employeeChangeStatusFn({ data: { params: { id }, body } }));
