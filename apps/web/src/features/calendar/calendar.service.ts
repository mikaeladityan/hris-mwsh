import { unwrapBff } from "@/lib/bff-result";
import { postSourceCsv } from "./source-csv.service";
import type {
    QueryCalendarChangeListDTO,
    QueryCalendarEntryDTO,
    QueryCalendarListDTO,
    RequestCalendarChangeCreateDTO,
    RequestCalendarChangeRejectDTO,
    RequestCalendarCreateDTO,
    RequestCalendarUpdateDTO,
    RequestLocationAssignmentCreateDTO,
    ResponseCalendarAssignmentDTO,
    ResponseCalendarAssignmentListDTO,
    ResponseCalendarChangeDTO,
    ResponseCalendarChangeListDTO,
    ResponseCalendarDTO,
    ResponseCalendarEntryListDTO,
    ResponseCalendarListDTO,
    ResponseCalendarSourceCsvDTO,
    ResponseCalendarSourceDayListDTO,
    ResponseCalendarSourceRunDTO,
    ResponseCalendarSourceRunListDTO,
    ResponseCalendarSourceStatusDTO,
} from "@/lib/contract-types";
import {
    calendarAssignmentsFn,
    calendarChangeApproveFn,
    calendarChangeCancelFn,
    calendarChangeDetailFn,
    calendarChangeListFn,
    calendarChangeRejectFn,
    calendarChangeSubmitFn,
    calendarCreateFn,
    calendarDetailFn,
    calendarEntriesFn,
    calendarLinkLocationFn,
    calendarListFn,
    calendarSourceDayListFn,
    calendarSourceRunListFn,
    calendarSourceRunStartFn,
    calendarSourceStatusFn,
    calendarUpdateFn,
} from "./calendar.functions";

// ── Calendars (endpoints 1 to 7) ──
export const list = async (params: QueryCalendarListDTO = {}): Promise<ResponseCalendarListDTO> =>
    unwrapBff(await calendarListFn({
        data: { query: { page: params.page, take: params.take, search: params.search, company_id: params.company_id, active: params.active } },
    }));
export const create = async (body: RequestCalendarCreateDTO): Promise<ResponseCalendarDTO> =>
    unwrapBff(await calendarCreateFn({ data: { body } }));
export const detail = async (id: string): Promise<ResponseCalendarDTO> =>
    unwrapBff(await calendarDetailFn({ data: { params: { id } } }));
export const update = async (id: string, body: RequestCalendarUpdateDTO): Promise<ResponseCalendarDTO> =>
    unwrapBff(await calendarUpdateFn({ data: { params: { id }, body } }));
export const entries = async (id: string, query: QueryCalendarEntryDTO): Promise<ResponseCalendarEntryListDTO> =>
    unwrapBff(await calendarEntriesFn({
        data: { params: { id }, query: { from: query.from, to: query.to, include_cancelled: query.include_cancelled } },
    }));
export const assignments = async (id: string): Promise<ResponseCalendarAssignmentListDTO> =>
    unwrapBff(await calendarAssignmentsFn({ data: { params: { id } } }));
export const linkLocation = async (body: RequestLocationAssignmentCreateDTO): Promise<ResponseCalendarAssignmentDTO> =>
    unwrapBff(await calendarLinkLocationFn({ data: { body } }));

// ── Change requests (endpoints 8 to 13) ──
export const changes = async (params: QueryCalendarChangeListDTO = {}): Promise<ResponseCalendarChangeListDTO> =>
    unwrapBff(await calendarChangeListFn({ data: { query: { scope: params.scope, page: params.page, take: params.take } } }));
export const submitChange = async (body: RequestCalendarChangeCreateDTO): Promise<ResponseCalendarChangeDTO> =>
    unwrapBff(await calendarChangeSubmitFn({ data: { body } }));
export const changeDetail = async (id: string): Promise<ResponseCalendarChangeDTO> =>
    unwrapBff(await calendarChangeDetailFn({ data: { params: { id } } }));
export const approve = async (id: string): Promise<ResponseCalendarChangeDTO> =>
    unwrapBff(await calendarChangeApproveFn({ data: { params: { id } } }));
export const reject = async (id: string, body: RequestCalendarChangeRejectDTO): Promise<ResponseCalendarChangeDTO> =>
    unwrapBff(await calendarChangeRejectFn({ data: { params: { id }, body } }));
export const cancel = async (id: string): Promise<ResponseCalendarChangeDTO> =>
    unwrapBff(await calendarChangeCancelFn({ data: { params: { id } } }));

// ── Holiday source (endpoints 14 to 17) ──
export const sourceStatus = async (): Promise<ResponseCalendarSourceStatusDTO> =>
    unwrapBff(await calendarSourceStatusFn({ data: {} }));
export const sourceRuns = async (): Promise<ResponseCalendarSourceRunListDTO> =>
    unwrapBff(await calendarSourceRunListFn({ data: {} }));
export const startSourceRun = async (): Promise<ResponseCalendarSourceRunDTO> =>
    unwrapBff(await calendarSourceRunStartFn({ data: {} }));
/** Endpoint 18: the CSV text goes through the server route of this app, as `text/csv` (`source-csv.service.ts`). */
export const uploadSourceCsv = async (csvText: string): Promise<ResponseCalendarSourceCsvDTO> => postSourceCsv(csvText);
export const sourceDays = async (year: number): Promise<ResponseCalendarSourceDayListDTO> =>
    unwrapBff(await calendarSourceDayListFn({ data: { query: { year } } }));
