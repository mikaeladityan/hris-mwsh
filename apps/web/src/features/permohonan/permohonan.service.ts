import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryPermohonanFormOptionsDTO,
    QueryPermohonanMeFormOptionsDTO,
    QueryPermohonanInboxListDTO,
    QueryPermohonanListDTO,
    QueryPermohonanLookupEmployeesDTO,
    QueryPermohonanMeListDTO,
    RequestPermohonanCancelDTO,
    RequestPermohonanCancellationDTO,
    RequestPermohonanCreateDTO,
    RequestPermohonanCreateOnBehalfDTO,
    RequestPermohonanDecisionDTO,
    RequestPermohonanPreviewDTO,
    RequestPermohonanPreviewOnBehalfDTO,
    ResponsePermohonanAttachmentUrlDTO,
    ResponsePermohonanEmployeeLookupDTO,
    ResponsePermohonanFormOptionsDTO,
    ResponsePermohonanInboxDTO,
    ResponsePermohonanInboxOvertimeOrderDTO,
    ResponsePermohonanPreviewDTO,
    ResponsePermohonanRequestDTO,
    ResponsePermohonanRequestListDTO,
} from "@/lib/contract-types";
import {
    permohonanAttachmentUrlFn,
    permohonanCreateFn,
    permohonanDecideFn,
    permohonanFormOptionsFn,
    permohonanGetFn,
    permohonanInboxListFn,
    permohonanInboxOvertimeOrderDecideFn,
    permohonanInboxOvertimeOrderGetFn,
    permohonanListFn,
    permohonanLookupEmployeesFn,
    permohonanMeAttachmentUrlFn,
    permohonanMeCancelFn,
    permohonanMeCancellationFn,
    permohonanMeCreateFn,
    permohonanMeFormOptionsFn,
    permohonanMeGetFn,
    permohonanMeListFn,
    permohonanMePreviewFn,
    permohonanPreviewFn,
} from "./permohonan.functions";
import { postCreateOnBehalfWithFiles, postCreateWithFiles } from "./permohonan-upload.service";

// ── Employee, own rows ────────────────────────────────────────────────────────
/** `work_date` sets the date of the `time_zone` in the answer (the zone of the work location on that date). */
export const meFormOptions = async (query: QueryPermohonanMeFormOptionsDTO): Promise<ResponsePermohonanFormOptionsDTO> =>
    unwrapBff(await permohonanMeFormOptionsFn({ data: { query } }));
export const mePreview = async (body: RequestPermohonanPreviewDTO): Promise<ResponsePermohonanPreviewDTO> =>
    unwrapBff(await permohonanMePreviewFn({ data: { body } }));
/** A request without a file, as JSON. A request with a file goes through the file route of the create form. */
export const meCreate = async (body: RequestPermohonanCreateDTO): Promise<ResponsePermohonanRequestDTO> =>
    unwrapBff(await permohonanMeCreateFn({ data: { body } }));
/** A request with files goes through the create route of this app (multipart, `permohonan-upload.service.ts`). */
export const meCreateWithFiles = async (body: RequestPermohonanCreateDTO, files: readonly File[]): Promise<ResponsePermohonanRequestDTO> =>
    postCreateWithFiles(body, files);
export const meList = async (query: QueryPermohonanMeListDTO = {}): Promise<ResponsePermohonanRequestListDTO> =>
    unwrapBff(await permohonanMeListFn({ data: { query } }));
export const meDetail = async (id: string): Promise<ResponsePermohonanRequestDTO> =>
    unwrapBff(await permohonanMeGetFn({ data: { params: { id } } }));
export const meCancel = async (id: string, body: RequestPermohonanCancelDTO): Promise<ResponsePermohonanRequestDTO> =>
    unwrapBff(await permohonanMeCancelFn({ data: { params: { id }, body } }));
export const meCancellation = async (id: string, body: RequestPermohonanCancellationDTO): Promise<ResponsePermohonanRequestDTO> =>
    unwrapBff(await permohonanMeCancellationFn({ data: { params: { id }, body } }));
/** The URL lives 60 seconds. Never cache it. */
export const meAttachmentUrl = async (id: string, aid: string): Promise<ResponsePermohonanAttachmentUrlDTO> =>
    unwrapBff(await permohonanMeAttachmentUrlFn({ data: { params: { id, aid } } }));

// ── Approval queue ────────────────────────────────────────────────────────────
/**
 * Inside the merge window (`page × take ≤ 1000`) the query holds `page`. Past it the query holds the `cursor` of the
 * last answer and no `page` (BR20). A partial answer is a value: `partial`, `failed_sources`, and null counts.
 */
export const inbox = async (query: QueryPermohonanInboxListDTO = {}): Promise<ResponsePermohonanInboxDTO> =>
    unwrapBff(await permohonanInboxListFn({ data: { query } }));
export const overtimeOrderDetail = async (id: string): Promise<ResponsePermohonanInboxOvertimeOrderDTO> =>
    unwrapBff(await permohonanInboxOvertimeOrderGetFn({ data: { params: { id } } }));
export const decideOvertimeOrder = async (id: string, body: RequestPermohonanDecisionDTO): Promise<ResponsePermohonanInboxOvertimeOrderDTO> =>
    unwrapBff(await permohonanInboxOvertimeOrderDecideFn({ data: { params: { id }, body } }));

// ── HR and approver reads, decision ───────────────────────────────────────────
export const listRequests = async (query: QueryPermohonanListDTO = {}): Promise<ResponsePermohonanRequestListDTO> =>
    unwrapBff(await permohonanListFn({ data: { query } }));
export const detail = async (id: string): Promise<ResponsePermohonanRequestDTO> =>
    unwrapBff(await permohonanGetFn({ data: { params: { id } } }));
export const attachmentUrl = async (id: string, aid: string): Promise<ResponsePermohonanAttachmentUrlDTO> =>
    unwrapBff(await permohonanAttachmentUrlFn({ data: { params: { id, aid } } }));
/** `step_order` is the step the approver saw. A difference from the current step answers 409 `STALE_STEP`. */
export const decide = async (id: string, body: RequestPermohonanDecisionDTO): Promise<ResponsePermohonanRequestDTO> =>
    unwrapBff(await permohonanDecideFn({ data: { params: { id }, body } }));

// ── HR create on behalf ───────────────────────────────────────────────────────
export const formOptions = async (query: QueryPermohonanFormOptionsDTO): Promise<ResponsePermohonanFormOptionsDTO> =>
    unwrapBff(await permohonanFormOptionsFn({ data: { query } }));
export const previewOnBehalf = async (body: RequestPermohonanPreviewOnBehalfDTO): Promise<ResponsePermohonanPreviewDTO> =>
    unwrapBff(await permohonanPreviewFn({ data: { body } }));
export const createOnBehalf = async (body: RequestPermohonanCreateOnBehalfDTO): Promise<ResponsePermohonanRequestDTO> =>
    unwrapBff(await permohonanCreateFn({ data: { body } }));
/** The HR create with files goes through the HR create route of this app (multipart, `permohonan-upload.service.ts`). */
export const createOnBehalfWithFiles = async (body: RequestPermohonanCreateOnBehalfDTO, files: readonly File[]): Promise<ResponsePermohonanRequestDTO> =>
    postCreateOnBehalfWithFiles(body, files);
export const lookupEmployees = async (query: QueryPermohonanLookupEmployeesDTO = {}): Promise<ResponsePermohonanEmployeeLookupDTO> =>
    unwrapBff(await permohonanLookupEmployeesFn({ data: { query } }));
