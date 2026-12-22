import { unwrapBff } from "@/lib/bff-result";
import type {
    QueryMeScheduleDTO,
    QueryScheduleAssignmentListDTO,
    QueryScheduleEmployeeLookupDTO,
    QueryScheduleStartDateDTO,
    QueryScheduleCycleListDTO,
    RequestScheduleCycleCreateDTO,
    RequestScheduleCycleReplaceDTO,
    RequestScheduleCycleUpdateDTO,
    ResponseScheduleCycleDTO,
    ResponseScheduleCycleListDTO,
    QueryScheduleRosterBoardDTO,
    ResponseScheduleBoardDTO,
    ResponseScheduleStartDateDTO,
    ResponseSchedulePatternDefaultsDTO,
    QuerySchedulePatternListDTO,
    QueryScheduleRosterCandidateDTO,
    QueryScheduleRosterDetailDTO,
    QueryScheduleRosterListDTO,
    RequestScheduleAssignmentCancelDTO,
    RequestScheduleAssignmentCreateDTO,
    RequestScheduleAssignmentEndDTO,
    RequestScheduleBulkFillDTO,
    RequestScheduleEntriesSaveDTO,
    RequestSchedulePatternCreateDTO,
    RequestSchedulePatternUpdateDTO,
    RequestScheduleRosterCopyPreviousDTO,
    RequestScheduleRosterCorrectionDTO,
    RequestScheduleRosterCreateDTO,
    RequestScheduleRosterReturnDTO,
    RequestScheduleRosterRevisionDTO,
    RequestScheduleRosterSubmitDTO,
    RequestScheduleVersionCancelDTO,
    RequestScheduleVersionCreateDTO,
    RequestScheduleVersionUpdateDTO,
    ResponseMeScheduleDTO,
    ResponseScheduleAssignmentDTO,
    ResponseScheduleAssignmentListDTO,
    ResponseScheduleBulkFillDTO,
    ResponseScheduleEmployeeCandidateListDTO,
    ResponseScheduleEmployeeLookupListDTO,
    ResponseScheduleEntriesSavedDTO,
    ResponseSchedulePatternDTO,
    ResponseSchedulePatternListDTO,
    ResponseScheduleRosterDTO,
    ResponseScheduleRosterListDTO,
    ResponseScheduleRosterStateDTO,
} from "@/lib/contract-types";
import {
    scheduleAssignmentCancelFn,
    scheduleAssignmentCreateFn,
    scheduleAssignmentEndFn,
    scheduleAssignmentListFn,
    scheduleBulkFillFn,
    scheduleCopyPreviousFn,
    scheduleEmployeeLookupFn,
    scheduleStartDateFn,
    scheduleCycleCreateFn,
    scheduleCycleDetailFn,
    scheduleCycleListFn,
    scheduleCycleReplaceFn,
    scheduleCycleUpdateFn,
    scheduleRosterBoardFn,
    schedulePatternDefaultsFn,
    scheduleEntriesSaveFn,
    scheduleMineFn,
    schedulePatternCreateFn,
    schedulePatternDetailFn,
    schedulePatternListFn,
    schedulePatternUpdateFn,
    scheduleRosterApproveFn,
    scheduleRosterCandidatesFn,
    scheduleRosterCorrectionFn,
    scheduleRosterCreateFn,
    scheduleRosterDetailFn,
    scheduleRosterListFn,
    scheduleRosterLockFn,
    scheduleRosterReturnFn,
    scheduleRosterRevisionFn,
    scheduleRosterSubmitFn,
    scheduleVersionCancelFn,
    scheduleVersionCreateFn,
    scheduleVersionUpdateFn,
} from "./schedule.functions";

// ── Patterns and versions ─────────────────────────────────────────────────────
export const listPatterns = async (query: QuerySchedulePatternListDTO = {}): Promise<ResponseSchedulePatternListDTO> =>
    unwrapBff(await schedulePatternListFn({ data: { query } }));

export const patternDetail = async (id: string): Promise<ResponseSchedulePatternDTO> =>
    unwrapBff(await schedulePatternDetailFn({ data: { params: { id } } }));

export const createPattern = async (body: RequestSchedulePatternCreateDTO): Promise<ResponseSchedulePatternDTO> =>
    unwrapBff(await schedulePatternCreateFn({ data: { body } }));

export const updatePattern = async (id: string, body: RequestSchedulePatternUpdateDTO): Promise<ResponseSchedulePatternDTO> =>
    unwrapBff(await schedulePatternUpdateFn({ data: { params: { id }, body } }));

export const createVersion = async (id: string, body: RequestScheduleVersionCreateDTO): Promise<ResponseSchedulePatternDTO> =>
    unwrapBff(await scheduleVersionCreateFn({ data: { params: { id }, body } }));

export const updateVersion = async (
    id: string,
    versionId: string,
    body: RequestScheduleVersionUpdateDTO,
): Promise<ResponseSchedulePatternDTO> =>
    unwrapBff(await scheduleVersionUpdateFn({ data: { params: { id, version_id: versionId }, body } }));

export const cancelVersion = async (
    id: string,
    versionId: string,
    body: RequestScheduleVersionCancelDTO,
): Promise<ResponseSchedulePatternDTO> =>
    unwrapBff(await scheduleVersionCancelFn({ data: { params: { id, version_id: versionId }, body } }));

// ── Assignments ───────────────────────────────────────────────────────────────
export const listAssignments = async (query: QueryScheduleAssignmentListDTO = {}): Promise<ResponseScheduleAssignmentListDTO> =>
    unwrapBff(await scheduleAssignmentListFn({ data: { query } }));

export const createAssignment = async (body: RequestScheduleAssignmentCreateDTO): Promise<ResponseScheduleAssignmentDTO> =>
    unwrapBff(await scheduleAssignmentCreateFn({ data: { body } }));

export const endAssignment = async (id: string, body: RequestScheduleAssignmentEndDTO): Promise<ResponseScheduleAssignmentDTO> =>
    unwrapBff(await scheduleAssignmentEndFn({ data: { params: { id }, body } }));

export const cancelAssignment = async (id: string, body: RequestScheduleAssignmentCancelDTO): Promise<ResponseScheduleAssignmentDTO> =>
    unwrapBff(await scheduleAssignmentCancelFn({ data: { params: { id }, body } }));

export const lookupEmployees = async (query: QueryScheduleEmployeeLookupDTO): Promise<ResponseScheduleEmployeeLookupListDTO> =>
    unwrapBff(await scheduleEmployeeLookupFn({ data: { query } }));

export const lookupStartDate = async (query: QueryScheduleStartDateDTO): Promise<ResponseScheduleStartDateDTO> =>
    unwrapBff(await scheduleStartDateFn({ data: { query } }));

// ── Siklus ────────────────────────────────────────────────────────────────────
export const listCycles = async (query: QueryScheduleCycleListDTO = {}): Promise<ResponseScheduleCycleListDTO> =>
    unwrapBff(await scheduleCycleListFn({ data: { query } }));

export const cycleDetail = async (id: string): Promise<ResponseScheduleCycleDTO> => unwrapBff(await scheduleCycleDetailFn({ data: { params: { id } } }));

export const createCycle = async (body: RequestScheduleCycleCreateDTO): Promise<ResponseScheduleCycleDTO> =>
    unwrapBff(await scheduleCycleCreateFn({ data: { body } }));

export const replaceCycle = async (id: string, body: RequestScheduleCycleReplaceDTO): Promise<ResponseScheduleCycleDTO> =>
    unwrapBff(await scheduleCycleReplaceFn({ data: { params: { id }, body } }));

export const updateCycle = async (id: string, body: RequestScheduleCycleUpdateDTO): Promise<ResponseScheduleCycleDTO> =>
    unwrapBff(await scheduleCycleUpdateFn({ data: { params: { id }, body } }));

export const lookupPatternDefaults =async (): Promise<ResponseSchedulePatternDefaultsDTO> =>
    unwrapBff(await schedulePatternDefaultsFn({ data: {} }));

// ── Rosters ───────────────────────────────────────────────────────────────────
export const listRosters = async (query: QueryScheduleRosterListDTO = {}): Promise<ResponseScheduleRosterListDTO> =>
    unwrapBff(await scheduleRosterListFn({ data: { query } }));

export const createRoster = async (body: RequestScheduleRosterCreateDTO): Promise<ResponseScheduleRosterDTO> =>
    unwrapBff(await scheduleRosterCreateFn({ data: { body } }));

export const rosterBoard = async (query: QueryScheduleRosterBoardDTO): Promise<ResponseScheduleBoardDTO> =>
    unwrapBff(await scheduleRosterBoardFn({ data: { query } }));

export const rosterDetail =async (id: string, query: QueryScheduleRosterDetailDTO = {}): Promise<ResponseScheduleRosterDTO> =>
    unwrapBff(await scheduleRosterDetailFn({ data: { params: { id }, query } }));

export const saveEntries = async (id: string, body: RequestScheduleEntriesSaveDTO): Promise<ResponseScheduleEntriesSavedDTO> =>
    unwrapBff(await scheduleEntriesSaveFn({ data: { params: { id }, body } }));

export const copyPrevious = async (id: string, body: RequestScheduleRosterCopyPreviousDTO): Promise<ResponseScheduleRosterDTO> =>
    unwrapBff(await scheduleCopyPreviousFn({ data: { params: { id }, body } }));

export const rosterCandidates = async (
    id: string,
    query: QueryScheduleRosterCandidateDTO = {},
): Promise<ResponseScheduleEmployeeCandidateListDTO> =>
    unwrapBff(await scheduleRosterCandidatesFn({ data: { params: { id }, query } }));

export const bulkFill = async (body: RequestScheduleBulkFillDTO): Promise<ResponseScheduleBulkFillDTO> =>
    unwrapBff(await scheduleBulkFillFn({ data: { body } }));

// ── Roster states ─────────────────────────────────────────────────────────────
export const submitRoster = async (id: string, body: RequestScheduleRosterSubmitDTO): Promise<ResponseScheduleRosterStateDTO> =>
    unwrapBff(await scheduleRosterSubmitFn({ data: { params: { id }, body } }));

export const returnRoster = async (id: string, body: RequestScheduleRosterReturnDTO): Promise<ResponseScheduleRosterStateDTO> =>
    unwrapBff(await scheduleRosterReturnFn({ data: { params: { id }, body } }));

export const approveRoster = async (id: string): Promise<ResponseScheduleRosterStateDTO> =>
    unwrapBff(await scheduleRosterApproveFn({ data: { params: { id } } }));

export const lockRoster = async (id: string): Promise<ResponseScheduleRosterStateDTO> =>
    unwrapBff(await scheduleRosterLockFn({ data: { params: { id } } }));

export const createRevision = async (id: string, body: RequestScheduleRosterRevisionDTO): Promise<ResponseScheduleRosterStateDTO> =>
    unwrapBff(await scheduleRosterRevisionFn({ data: { params: { id }, body } }));

export const correctEntry = async (id: string, body: RequestScheduleRosterCorrectionDTO): Promise<ResponseScheduleRosterStateDTO> =>
    unwrapBff(await scheduleRosterCorrectionFn({ data: { params: { id }, body } }));

// ── Jadwal Saya ───────────────────────────────────────────────────────────────
export const mySchedule = async (query: QueryMeScheduleDTO = {}): Promise<ResponseMeScheduleDTO> =>
    unwrapBff(await scheduleMineFn({ data: { query } }));
