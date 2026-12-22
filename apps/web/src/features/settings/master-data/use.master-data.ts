import { skipToken, useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type {
    QuerySettingsCompanyDTO,
    QuerySettingsLocationDTO,
    QuerySettingsReferenceItemDTO,
    RequestSettingsCompanyCreateDTO,
    RequestSettingsCompanyUpdateDTO,
    RequestSettingsLocationCreateDTO,
    RequestSettingsLocationUpdateDTO,
    RequestSettingsReferenceItemCreateDTO,
    RequestSettingsReferenceItemUpdateDTO,
    ResponseSettingsCompanyDTO,
    ResponseSettingsLocationDTO,
    ResponseSettingsReferenceItemDTO,
} from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import { useSettingsAttemptSlot, useSettingsCommand, type SettingsSlot } from "../settings-command";
import type { SettingsFeedFilters } from "../settings-feed";
import { MASTER_DATA_DEPENDENTS, useSettingsScope } from "../settings-keys";
import { inUseMessage, referenceObject, savedMessage } from "./master-data.labels";
import { masterDataQueries } from "./master-data.queries";
import * as masterDataService from "./master-data.service";

type WithoutKey<T> = Omit<T, "idempotency_key">;

// ── READ ──────────────────────────────────────────────────────────────────────
export function useCompanyList(filters: SettingsFeedFilters<QuerySettingsCompanyDTO>, enabled = true) {
    const options = masterDataQueries.companies(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useLocationList(filters: SettingsFeedFilters<QuerySettingsLocationDTO>, enabled = true) {
    const options = masterDataQueries.locations(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useReferenceItemList(
    kind: string,
    filters: SettingsFeedFilters<QuerySettingsReferenceItemDTO>,
    enabled = true,
) {
    const options = masterDataQueries.items(useSettingsScope(), kind, filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
// Resend codes (FS12): none. Every create runs its validation or scope guards before the replay check
// (`VALIDATION_ERROR`, `FORBIDDEN`), or after it with a code that the route guards also answer (`NOT_FOUND`), and a
// duplicate code answers `CONFLICT`, which is also the answer of a replay whose stored row left the scope
// (`errReplayGone`). So a rejected resend always keeps the outcome uncertain. An update has no replay check at all.
const MASTER_DATA_POST_REPLAY_CODES: readonly string[] = [];

type MasterDataResult = ResponseSettingsCompanyDTO | ResponseSettingsLocationDTO | ResponseSettingsReferenceItemDTO;

/**
 * One save of the side panel. The body of a create holds no key (the outcome layer adds it). An update is a PATCH
 * without a key: the outcome layer still holds its attempt, so a lost answer keeps the form and resends the same body.
 */
export type MasterDataCommand =
    | { op: "company-create"; body: WithoutKey<RequestSettingsCompanyCreateDTO> }
    | { op: "company-update"; id: string; body: RequestSettingsCompanyUpdateDTO }
    | { op: "location-create"; body: WithoutKey<RequestSettingsLocationCreateDTO> }
    | { op: "location-update"; id: string; body: RequestSettingsLocationUpdateDTO }
    | { op: "item-create"; kind: string; body: WithoutKey<RequestSettingsReferenceItemCreateDTO> }
    | { op: "item-update"; kind: string; id: string; body: RequestSettingsReferenceItemUpdateDTO };

/** What an attempt is for: the panel (list and row), so a form of another row cannot take its attempt. */
type MasterDataTarget = { panel: string };
export type MasterDataSlot = SettingsSlot<MasterDataCommand, MasterDataTarget>;

/** The slot of the master data panel. Call it in the component that stays mounted while the sheet closes (FS12). */
export const useMasterDataSlot = (): MasterDataSlot => useSettingsAttemptSlot<MasterDataCommand, MasterDataTarget>();

function execute(command: MasterDataCommand, idempotency_key: string): Promise<MasterDataResult> {
    switch (command.op) {
        case "company-create":
            return masterDataService.createCompany({ ...command.body, idempotency_key });
        case "company-update":
            return masterDataService.updateCompany(command.id, command.body);
        case "location-create":
            return masterDataService.createLocation({ ...command.body, idempotency_key });
        case "location-update":
            return masterDataService.updateLocation(command.id, command.body);
        case "item-create":
            return masterDataService.createItem(command.kind, { ...command.body, idempotency_key });
        case "item-update":
            return masterDataService.updateItem(command.kind, command.id, command.body);
    }
}

// The toast text is the one of `ui.md` → States (Success toasts).
function successMessage(command: MasterDataCommand): string {
    switch (command.op) {
        case "company-create":
            return "Perusahaan ditambahkan";
        case "company-update":
            return savedMessage("Perusahaan", command.body.active);
        case "location-create":
            return "Lokasi ditambahkan";
        case "location-update":
            return savedMessage("Lokasi", command.body.active);
        case "item-create":
            return `${referenceObject(command.kind)} ditambahkan`;
        case "item-update":
            return savedMessage(referenceObject(command.kind), command.body.active);
    }
}

/**
 * Create and edit master data in the side panel. `panel` names the list and the row (`companies:new`,
 * `companies:<id>`): the attempt in the slot belongs to this hook only when it names the same panel.
 */
export function useFormMasterData(slot: MasterDataSlot, panel: string) {
    return useSettingsCommand<MasterDataCommand, MasterDataResult, MasterDataTarget>({
        slot,
        target: { panel },
        ownsAttempt: (attempt) => attempt.target.panel === panel,
        postReplayCodes: MASTER_DATA_POST_REPLAY_CODES,
        dependents: MASTER_DATA_DEPENDENTS,
        execute,
        successToast: (_result, command) => ({ title: "Data Master", message: successMessage(command) }),
    });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/** Activate, deactivate, and delete. A 409 on a delete (the row is in use) arrives as a toast. */
export function useActionMasterData() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();
    const done = (object: string) => () => {
        setNotif({ title: "Data Master", message: `${object} dihapus` });
        invalidateKeys(qc, MASTER_DATA_DEPENDENTS);
    };
    const saved = (message: string) => {
        setNotif({ title: "Data Master", message });
        invalidateKeys(qc, MASTER_DATA_DEPENDENTS);
    };
    // A 409 means a version or another record uses the item (BR31): the toast says to deactivate it.
    const failed = (object: string) => (err: ApiClientError) =>
        setError({ message: err.status === 409 ? inUseMessage(object) : err.message || `Gagal menghapus ${object.toLowerCase()}` });

    // The active switch of a list row is a PATCH without a key and without a form: the toast shows its failure.
    const updateCompany = useMutation<ResponseSettingsCompanyDTO, ApiClientError, { id: string; body: RequestSettingsCompanyUpdateDTO }>({
        mutationFn: ({ id, body }) => masterDataService.updateCompany(id, body),
        onSuccess: (_row, { body }) => saved(savedMessage("Perusahaan", body.active)),
    });
    const updateLocation = useMutation<ResponseSettingsLocationDTO, ApiClientError, { id: string; body: RequestSettingsLocationUpdateDTO }>({
        mutationFn: ({ id, body }) => masterDataService.updateLocation(id, body),
        onSuccess: (_row, { body }) => saved(savedMessage("Lokasi", body.active)),
    });
    const updateItem = useMutation<
        ResponseSettingsReferenceItemDTO,
        ApiClientError,
        { kind: string; id: string; body: RequestSettingsReferenceItemUpdateDTO }
    >({
        mutationFn: ({ kind, id, body }) => masterDataService.updateItem(kind, id, body),
        onSuccess: (_row, { kind, body }) => saved(savedMessage(referenceObject(kind), body.active)),
    });

    const removeCompany = useMutation<void, ApiClientError, string>({
        mutationFn: (id) => masterDataService.removeCompany(id),
        onSuccess: done("Perusahaan"),
        onError: failed("Perusahaan"),
    });
    const removeLocation = useMutation<void, ApiClientError, string>({
        mutationFn: (id) => masterDataService.removeLocation(id),
        onSuccess: done("Lokasi"),
        onError: failed("Lokasi"),
    });
    const removeItem = useMutation<void, ApiClientError, { kind: string; id: string }>({
        mutationFn: ({ kind, id }) => masterDataService.removeItem(kind, id),
        onSuccess: (_void, { kind }) => done(referenceObject(kind))(),
        onError: (err, { kind }) => failed(referenceObject(kind))(err),
    });
    return { updateCompany, updateLocation, updateItem, removeCompany, removeLocation, removeItem };
}
