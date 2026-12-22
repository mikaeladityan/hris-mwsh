import { useCallback, useMemo } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useAtomValue, useSetAtom } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { EMPLOYEE_KEY } from "@/features/employee/employee.queries";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import type { ApiClientError } from "@/lib/api-error";
import type {
    RequestAssignmentCancelDTO,
    RequestAssignmentCreateDTO,
    RequestContractCancelDTO,
    RequestContractCreateDTO,
    RequestContractTypeCreateDTO,
    RequestContractTypeUpdateDTO,
    ResponseAssignmentDTO,
    ResponseContractDTO,
    ResponseContractTypeDTO,
} from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { hasFieldIssues } from "@/lib/utils/error";
import { errorAtom, notificationAtom } from "@/shared/store";
import type { QueryExpiringContractDTO } from "@hris/shared/organization/expiring-query.schema";
import { ORGANIZATION_KEY, organizationQueries } from "./organization.queries";
import * as organizationService from "./organization.service";

// `useSearch` resolves `from` against the route ID (group included);
// `useNavigate` resolves `from` against the fullPath (group stripped).
const ROUTE_ID = "/(application)/organization/contracts/expiring";
const ROUTE_PATH = "/organization/contracts/expiring";

// ── READ ──────────────────────────────────────────────────────────────────────
// The reads of one employee and the worklist wait for `employee:read` (L073). The API `RequirePerm` stays the authority.

/** The assignment history of one employee. Without `asOf` it is the full history (O-AC44). */
export function useAssignments(employeeId: string | undefined, asOf?: string) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = organizationQueries.assignments(user?.id ?? "", employeeId ?? "", asOf);
    return useQuery({ ...options, queryFn: employeeId && user && has(PERMISSIONS.employee.read) ? options.queryFn : skipToken });
}

/** The contract history of one employee. */
export function useContracts(employeeId: string | undefined) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = organizationQueries.contracts(user?.id ?? "", employeeId ?? "");
    return useQuery({ ...options, queryFn: employeeId && user && has(PERMISSIONS.employee.read) ? options.queryFn : skipToken });
}

/** The worklist `Kontrak Segera Habis`. */
export function useExpiringContracts(params: QueryExpiringContractDTO) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = organizationQueries.expiring(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: user && has(PERMISSIONS.employee.read) ? options.queryFn : skipToken });
}

// Lookups need no permission key (`organization/api.md`).
export const useDivisionLookup = (params: Parameters<typeof organizationQueries.divisions>[0] = {}) =>
    useQuery(organizationQueries.divisions(params));
export const usePositionLookup = (params: Parameters<typeof organizationQueries.positions>[0] = {}) =>
    useQuery(organizationQueries.positions(params));
export const useContractTypeLookup = (params: Parameters<typeof organizationQueries.contractTypes>[0] = {}) =>
    useQuery(organizationQueries.contractTypes(params));

// ── TableState of the worklist — URL state via TanStack Router (FD04) ─────────
export function useExpiringTableState() {
    const navigate = useNavigate({ from: ROUTE_PATH });
    const search = useSearch({ from: ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryExpiringContractDTO>) =>
            navigate({
                from: ROUTE_PATH,
                search: (prev: QueryExpiringContractDTO) => ({ ...prev, ...next }),
            }),
        [navigate],
    );

    const queryParams = useMemo<QueryExpiringContractDTO>(
        () => ({ page: search.page ?? 1, within_days: search.within_days, company_id: search.company_id }),
        [search],
    );

    return {
        queryParams,
        page: queryParams.page ?? 1,
        setPage: (page: number) => patch({ page }),
        setWithinDays: (within_days?: number) => patch({ within_days, page: 1 }),
        setCompany: (company_id?: string) => patch({ company_id, page: 1 }),
    };
}

// ── WRITE with an idempotency key (FS10, FS12) ────────────────────────────────
// Resend codes: none. The Go routes of the `be` track are not in this branch, so no code is proven to come only after
// the replay check. A rejected resend stays uncertain. Revisit at the O7 integration.
const POST_REPLAY_CODES: readonly string[] = [];
// The API answers 409 with this code when a key meets another body (`organization/api.md`).
const RELEASE_CODES = ["IDEMPOTENCY_KEY_REUSED"] as const;
// A change of the placement or the contract moves the effective assignment shown on the employee pages.
const EMPLOYEE_DEPENDENTS = [ORGANIZATION_KEY, EMPLOYEE_KEY] as const;

/** The create request without its key: the outcome layer adds one `idempotency_key` per attempt. */
export type AssignmentCreateCommand = Omit<RequestAssignmentCreateDTO, "idempotency_key">;
export type ContractCreateCommand = Omit<RequestContractCreateDTO, "idempotency_key">;
/** The employee the attempt is for: the slot keeps one attempt, and a page of another employee cannot send. */
type EmployeeTarget = { employeeId: string };
export type AssignmentCreateSlot = SessionCommandSlot<AssignmentCreateCommand, EmployeeTarget>;
export type ContractCreateSlot = SessionCommandSlot<ContractCreateCommand, EmployeeTarget>;

/** Call these in the component that stays mounted while the form shows (FS12). */
export const useAssignmentCreateSlot = (): AssignmentCreateSlot =>
    useCommandAttemptSlot<AssignmentCreateCommand, SessionCommandIdentity, EmployeeTarget>();
export const useContractCreateSlot = (): ContractCreateSlot =>
    useCommandAttemptSlot<ContractCreateCommand, SessionCommandIdentity, EmployeeTarget>();

export function useFormAssignmentCreate(slot: AssignmentCreateSlot, employeeId: string) {
    return useSessionCommand<AssignmentCreateCommand, ResponseAssignmentDTO, EmployeeTarget>({
        slot,
        target: { employeeId },
        ownsAttempt: (attempt) => attempt.target.employeeId === employeeId,
        execute: (command, idempotency_key) => organizationService.createAssignment(employeeId, { ...command, idempotency_key }),
        postReplayCodes: POST_REPLAY_CODES,
        releaseCodes: RELEASE_CODES,
        dependents: EMPLOYEE_DEPENDENTS,
        successToast: () => ({ title: "Tambah Penempatan", message: "Penempatan ditambahkan" }),
    });
}

export function useFormContractCreate(slot: ContractCreateSlot, employeeId: string) {
    return useSessionCommand<ContractCreateCommand, ResponseContractDTO, EmployeeTarget>({
        slot,
        target: { employeeId },
        ownsAttempt: (attempt) => attempt.target.employeeId === employeeId,
        execute: (command, idempotency_key) => organizationService.createContract(employeeId, { ...command, idempotency_key }),
        postReplayCodes: POST_REPLAY_CODES,
        releaseCodes: RELEASE_CODES,
        dependents: EMPLOYEE_DEPENDENTS,
        successToast: () => ({ title: "Tambah Kontrak", message: "Kontrak ditambahkan" }),
    });
}

// ── WRITE — contract type master data ─────────────────────────────────────────
// A 409 shows on a field of the panel. A 400 or 422 shows there only with validation issues; a rule answer without
// details has no field, so the hook toasts it (one channel, DS-M).
const shownOnField = (err: ApiClientError): boolean => err.status === 409 || hasFieldIssues(err);
export function useFormContractType() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const refresh = () => qc.invalidateQueries({ queryKey: ORGANIZATION_KEY, type: "all" });

    const create = useMutation<ResponseContractTypeDTO, ApiClientError, RequestContractTypeCreateDTO>({
        mutationFn: (body) => organizationService.createContractType(body),
        onSuccess: () => {
            setNotif({ title: "Tambah Jenis Kontrak", message: "Jenis kontrak ditambahkan" });
            refresh();
        },
        // A 409 or an answer with validation issues shows on a field of the panel (O-AC22); any other answer has no field, so this toast shows it (DS-M).
        onError: (err) => {
            if (!shownOnField(err)) setErr({ message: err.message });
        },
    });

    const update = useMutation<ResponseContractTypeDTO, ApiClientError, { id: string; body: RequestContractTypeUpdateDTO }>({
        mutationFn: ({ id, body }) => organizationService.updateContractType(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Jenis Kontrak", message: "Jenis kontrak diperbarui" });
            refresh();
        },
        // The panel shows these on a field. A caller without a form (the row menu) reports the failure itself.
        onError: (err) => {
            if (!shownOnField(err)) setErr({ message: err.message });
        },
    });

    return { create, update };
}

// ── ACTION — cancel a row, delete a contract type ─────────────────────────────
export function useActionOrganization() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const refreshEmployeeViews = () => {
        qc.invalidateQueries({ queryKey: ORGANIZATION_KEY, type: "all" });
        qc.invalidateQueries({ queryKey: EMPLOYEE_KEY, type: "all" });
    };

    const cancelAssignment = useMutation<ResponseAssignmentDTO, ApiClientError, { id: string; body: RequestAssignmentCancelDTO }>({
        mutationFn: ({ id, body }) => organizationService.cancelAssignment(id, body),
        onSuccess: () => {
            setNotif({ title: "Batalkan Penempatan", message: "Penempatan dibatalkan" });
            refreshEmployeeViews();
        },
        // An answer with validation issues shows on the reason field of the dialog; any other answer has no field, so this toast shows it (DS-M).
        onError: (err) => {
            if (!hasFieldIssues(err)) setErr({ message: err.message });
        },
    });

    const cancelContract = useMutation<ResponseContractDTO, ApiClientError, { id: string; body: RequestContractCancelDTO }>({
        mutationFn: ({ id, body }) => organizationService.cancelContract(id, body),
        onSuccess: () => {
            setNotif({ title: "Batalkan Kontrak", message: "Kontrak dibatalkan" });
            refreshEmployeeViews();
        },
        // An answer with validation issues shows on the reason field of the dialog; any other answer has no field, so this toast shows it (DS-M).
        onError: (err) => {
            if (!hasFieldIssues(err)) setErr({ message: err.message });
        },
    });

    const deleteContractType = useMutation<void, ApiClientError, string>({
        mutationFn: (id) => organizationService.deleteContractType(id),
        onSuccess: () => {
            setNotif({ title: "Hapus Jenis Kontrak", message: "Jenis kontrak dihapus" });
            qc.invalidateQueries({ queryKey: ORGANIZATION_KEY, type: "all" });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    return { cancelAssignment, cancelContract, deleteContractType };
}
