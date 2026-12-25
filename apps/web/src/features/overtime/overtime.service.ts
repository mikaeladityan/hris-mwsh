import { unwrapBff } from "@/lib/bff-result";
import type {
    OvertimeHolidayWorkRowDTO,
    QueryOvertimeHolidayWorkListDTO,
    QueryOvertimeLookupEmployeesDTO,
    QueryOvertimeMeOrderListDTO,
    QueryOvertimeOrderListDTO,
    QueryOvertimeRealizationListDTO,
    RequestOvertimeAcceptDTO,
    RequestOvertimeDeclineDTO,
    RequestOvertimeHolidayDecisionDTO,
    RequestOvertimeOrderCancelDTO,
    RequestOvertimeOrderCreateDTO,
    RequestOvertimePreviewDTO,
    RequestOvertimeVerificationDTO,
    ResponseOvertimeEmployeeLookupDTO,
    ResponseOvertimeHolidayWorkListDTO,
    ResponseOvertimeMyOrderDTO,
    ResponseOvertimeMyOrderListDTO,
    ResponseOvertimeOrderDTO,
    ResponseOvertimeOrderListDTO,
    ResponseOvertimePreviewDTO,
    ResponseOvertimeRealizationDTO,
    ResponseOvertimeRealizationListDTO,
} from "@/lib/contract-types";
import {
    overtimeHolidayWorkDecideFn,
    overtimeHolidayWorkListFn,
    overtimeLookupEmployeesFn,
    overtimeMeOrderAcceptFn,
    overtimeMeOrderDeclineFn,
    overtimeMeOrderGetFn,
    overtimeMeOrderListFn,
    overtimeOrderCancelFn,
    overtimeOrderCreateFn,
    overtimeOrderGetFn,
    overtimeOrderListFn,
    overtimeOrderPreviewFn,
    overtimeRealizationGetFn,
    overtimeRealizationListFn,
    overtimeRealizationVerifyFn,
} from "./overtime.functions";

// ── Employee, own rows ────────────────────────────────────────────────────────
export const myOrders = async (query: QueryOvertimeMeOrderListDTO = {}): Promise<ResponseOvertimeMyOrderListDTO> =>
    unwrapBff(await overtimeMeOrderListFn({ data: { query } }));
export const myOrder = async (id: string): Promise<ResponseOvertimeMyOrderDTO> =>
    unwrapBff(await overtimeMeOrderGetFn({ data: { params: { id } } }));
/** The body holds the `row_version` that the page loaded as `expected_version`. */
export const acceptOrder = async (id: string, body: RequestOvertimeAcceptDTO): Promise<ResponseOvertimeMyOrderDTO> =>
    unwrapBff(await overtimeMeOrderAcceptFn({ data: { params: { id }, body } }));
export const declineOrder = async (id: string, body: RequestOvertimeDeclineDTO): Promise<ResponseOvertimeMyOrderDTO> =>
    unwrapBff(await overtimeMeOrderDeclineFn({ data: { params: { id }, body } }));

// ── Orders ────────────────────────────────────────────────────────────────────
export const listOrders = async (query: QueryOvertimeOrderListDTO = {}): Promise<ResponseOvertimeOrderListDTO> =>
    unwrapBff(await overtimeOrderListFn({ data: { query } }));
export const orderDetail = async (id: string): Promise<ResponseOvertimeOrderDTO> =>
    unwrapBff(await overtimeOrderGetFn({ data: { params: { id } } }));
/** The preview writes nothing and takes no key. The window is UTC, the same value that the create call sends. */
export const previewOrder = async (body: RequestOvertimePreviewDTO): Promise<ResponseOvertimePreviewDTO> =>
    unwrapBff(await overtimeOrderPreviewFn({ data: { body } }));
export const createOrder = async (body: RequestOvertimeOrderCreateDTO): Promise<ResponseOvertimeOrderDTO> =>
    unwrapBff(await overtimeOrderCreateFn({ data: { body } }));
export const cancelOrder = async (id: string, body: RequestOvertimeOrderCancelDTO): Promise<ResponseOvertimeOrderDTO> =>
    unwrapBff(await overtimeOrderCancelFn({ data: { params: { id }, body } }));
/** `work_date` is required: the list of direct reports changes with the date. */
export const lookupEmployees = async (query: QueryOvertimeLookupEmployeesDTO): Promise<ResponseOvertimeEmployeeLookupDTO> =>
    unwrapBff(await overtimeLookupEmployeesFn({ data: { query } }));

// ── Realizations ──────────────────────────────────────────────────────────────
export const listRealizations = async (query: QueryOvertimeRealizationListDTO = {}): Promise<ResponseOvertimeRealizationListDTO> =>
    unwrapBff(await overtimeRealizationListFn({ data: { query } }));
export const realizationDetail = async (id: string): Promise<ResponseOvertimeRealizationDTO> =>
    unwrapBff(await overtimeRealizationGetFn({ data: { params: { id } } }));
/** The body holds the `revision_no` that the page loaded as `expected_revision` (0 for the first verification). */
export const verifyRealization = async (id: string, body: RequestOvertimeVerificationDTO): Promise<ResponseOvertimeRealizationDTO> =>
    unwrapBff(await overtimeRealizationVerifyFn({ data: { params: { id }, body } }));

// ── Holiday work ──────────────────────────────────────────────────────────────
/** Every row carries `proposal_revision` and `ready`. The catalog has no detail route, so the dialog reads the list row. */
export const listHolidayWork = async (query: QueryOvertimeHolidayWorkListDTO = {}): Promise<ResponseOvertimeHolidayWorkListDTO> =>
    unwrapBff(await overtimeHolidayWorkListFn({ data: { query } }));
/** The body holds the `proposal_revision` that the row showed as `expected_proposal_revision`. */
export const decideHolidayWork = async (id: string, body: RequestOvertimeHolidayDecisionDTO): Promise<OvertimeHolidayWorkRowDTO> =>
    unwrapBff(await overtimeHolidayWorkDecideFn({ data: { params: { id }, body } }));
