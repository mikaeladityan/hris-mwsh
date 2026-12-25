import { unwrapBff } from "@/lib/bff-result";
import { uploadCsv } from "@/lib/import-upload";
import type {
    ImportEnqueuedDTO,
    ImportRunStatusDTO,
    LeaveAdjustmentImportPreviewDTO,
    QueryLeaveAdjustmentImportListDTO,
    QueryLeaveBalanceLedgerDTO,
    QueryLeaveBalanceListDTO,
    QueryLeaveLookupEmployeesDTO,
    QueryLeaveMeLedgerDTO,
    QueryLeaveTypeListDTO,
    RequestLeaveAdjustmentDTO,
    RequestLeaveTypeCreateDTO,
    RequestLeaveTypeToggleDTO,
    RequestLeaveTypeUpdateDTO,
    ResponseLeaveAdjustmentDTO,
    ResponseLeaveAdjustmentRunListDTO,
    ResponseLeaveBalanceDetailDTO,
    ResponseLeaveBalanceListDTO,
    ResponseLeaveEmployeeLookupDTO,
    ResponseLeaveLedgerListDTO,
    ResponseLeaveMyBalancesDTO,
    ResponseLeaveMyLedgerDTO,
    ResponseLeaveTypeDTO,
    ResponseLeaveTypeListDTO,
} from "@/lib/contract-types";
import {
    leaveAdjustFn,
    leaveBalanceDetailFn,
    leaveBalanceLedgerFn,
    leaveBalanceListFn,
    leaveEmployeeLookupFn,
    leaveImportExecuteFn,
    leaveImportListFn,
    leaveImportStatusFn,
    leaveMyBalancesFn,
    leaveMyLedgerFn,
    leaveTypeActivateFn,
    leaveTypeCreateFn,
    leaveTypeDeactivateFn,
    leaveTypeDetailFn,
    leaveTypeListFn,
    leaveTypeUpdateFn,
} from "./leave.functions";
import { LEAVE_IMPORT_UPLOAD_PATH } from "./leave.import.rules";

// ── Employee, own rows ────────────────────────────────────────────────────────
export const myBalances = async (): Promise<ResponseLeaveMyBalancesDTO> => unwrapBff(await leaveMyBalancesFn({ data: {} }));
export const myLedger = async (query: QueryLeaveMeLedgerDTO = {}): Promise<ResponseLeaveMyLedgerDTO> =>
    unwrapBff(await leaveMyLedgerFn({ data: { query } }));

// ── HR balances ───────────────────────────────────────────────────────────────
export const listBalances = async (query: QueryLeaveBalanceListDTO = {}): Promise<ResponseLeaveBalanceListDTO> =>
    unwrapBff(await leaveBalanceListFn({ data: { query } }));
export const balanceDetail = async (employeeId: string): Promise<ResponseLeaveBalanceDetailDTO> =>
    unwrapBff(await leaveBalanceDetailFn({ data: { params: { employee_id: employeeId } } }));
export const balanceLedger = async (employeeId: string, query: QueryLeaveBalanceLedgerDTO = {}): Promise<ResponseLeaveLedgerListDTO> =>
    unwrapBff(await leaveBalanceLedgerFn({ data: { params: { employee_id: employeeId }, query } }));
/** The body holds `days` (steps of 0.5), never `units` (AC18). */
export const adjust = async (employeeId: string, body: RequestLeaveAdjustmentDTO): Promise<ResponseLeaveAdjustmentDTO> =>
    unwrapBff(await leaveAdjustFn({ data: { params: { employee_id: employeeId }, body } }));
export const lookupEmployees = async (query: QueryLeaveLookupEmployeesDTO = {}): Promise<ResponseLeaveEmployeeLookupDTO> =>
    unwrapBff(await leaveEmployeeLookupFn({ data: { query } }));

// ── Adjustment import ─────────────────────────────────────────────────────────
/** `POST /adjustment-imports/preview`: the file and the one reason go to the app route, never to the API (BR16). */
export const uploadAdjustmentPreview = (file: File, reason: string): Promise<LeaveAdjustmentImportPreviewDTO> =>
    uploadCsv<LeaveAdjustmentImportPreviewDTO>(LEAVE_IMPORT_UPLOAD_PATH, file, { reason });
/** The body holds the `import_id` only. A second execute of one run answers 409 `NOT_PREVIEWED`. */
export const executeImport = async (importId: string): Promise<ImportEnqueuedDTO> =>
    unwrapBff(await leaveImportExecuteFn({ data: { body: { import_id: importId } } }));
/** A `previewed`, unknown, or foreign run answers 404 (BR18). */
export const importStatus = async (importId: string): Promise<ImportRunStatusDTO> =>
    unwrapBff(await leaveImportStatusFn({ data: { params: { import_id: importId } } }));
export const listImports = async (query: QueryLeaveAdjustmentImportListDTO = {}): Promise<ResponseLeaveAdjustmentRunListDTO> =>
    unwrapBff(await leaveImportListFn({ data: { query } }));

// ── Leave types ───────────────────────────────────────────────────────────────
export const listTypes = async (query: QueryLeaveTypeListDTO = {}): Promise<ResponseLeaveTypeListDTO> =>
    unwrapBff(await leaveTypeListFn({ data: { query } }));
export const typeDetail = async (id: string): Promise<ResponseLeaveTypeDTO> =>
    unwrapBff(await leaveTypeDetailFn({ data: { params: { id } } }));
export const createType = async (body: RequestLeaveTypeCreateDTO): Promise<ResponseLeaveTypeDTO> =>
    unwrapBff(await leaveTypeCreateFn({ data: { body } }));
export const updateType = async (id: string, body: RequestLeaveTypeUpdateDTO): Promise<ResponseLeaveTypeDTO> =>
    unwrapBff(await leaveTypeUpdateFn({ data: { params: { id }, body } }));
export const deactivateType = async (id: string, body: RequestLeaveTypeToggleDTO): Promise<ResponseLeaveTypeDTO> =>
    unwrapBff(await leaveTypeDeactivateFn({ data: { params: { id }, body } }));
export const activateType = async (id: string, body: RequestLeaveTypeToggleDTO): Promise<ResponseLeaveTypeDTO> =>
    unwrapBff(await leaveTypeActivateFn({ data: { params: { id }, body } }));
