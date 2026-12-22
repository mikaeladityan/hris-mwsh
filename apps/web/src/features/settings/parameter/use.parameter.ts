import { skipToken, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import type {
    QuerySettingsHistoryDTO,
    QuerySettingsImpactDTO,
    QuerySettingsParameterDTO,
    QuerySettingsVersionDTO,
    RequestSettingsVersionCancelDTO,
    RequestSettingsVersionDTO,
    ResponseSettingsChangeDTO,
    ResponseSettingsVersionDTO,
} from "@/lib/contract-types";
import { useSettingsAttemptSlot, useSettingsCommand, type SettingsSlot } from "../settings-command";
import type { SettingsFeedFilters } from "../settings-feed";
import { SETTINGS_KEYS, useSettingsScope } from "../settings-keys";
import { parameterQueries } from "./parameter.queries";
import * as parameterService from "./parameter.service";

export type VersionWriteResult =ResponseSettingsVersionDTO | ResponseSettingsChangeDTO;
type WithoutKey<T> = Omit<T, "idempotency_key">;

// A write that answers 202 returns a pending change; a 201 or 200 returns the version.
export const isSettingsChange = (result: VersionWriteResult): result is ResponseSettingsChangeDTO =>
    "target_type" in result;

// A version write also changes the approvals worklist (a sensitive entry starts a pending change).
const VERSION_DEPENDENTS = [SETTINGS_KEYS.parameter, SETTINGS_KEYS.approval] as const;

// ── READ ──────────────────────────────────────────────────────────────────────
// Every read takes `enabled` (the screen's permission check) and gates with `skipToken` (FD10).
export function useParameterList(filters: SettingsFeedFilters<QuerySettingsParameterDTO>, enabled = true) {
    const options = parameterQueries.list(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useParameterDetail(key: string | undefined, enabled = true) {
    const options = parameterQueries.detail(useSettingsScope(), key ?? "");
    return useQuery({ ...options, queryFn: enabled && key ? options.queryFn : skipToken });
}

export function useParameterVersions(key: string, filters: SettingsFeedFilters<QuerySettingsVersionDTO>, enabled = true) {
    const options = parameterQueries.versions(useSettingsScope(), key, filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useParameterHistory(filters: SettingsFeedFilters<QuerySettingsHistoryDTO>, enabled = true) {
    const options = parameterQueries.history(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

/** The impact preview. A `null` query keeps it idle until the form holds a complete scope and date. */
export function useParameterImpact(key: string, query: QuerySettingsImpactDTO | null) {
    const options = parameterQueries.impact(useSettingsScope(), key, query ?? { scope_level: "global", effective_from: "" });
    return useQuery({ ...options, queryFn: query ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
// Resend codes (FS12): the codes a resend answer carries only when the server ran its check after the replay check.
// None of the version writes has one. `CONFLICT` is also the answer of a replay whose stored result left the scope
// (`errReplayGone`), and `FORBIDDEN`, `NOT_FOUND`, and `VALIDATION_ERROR` also come from the route guards or from the
// parameter load before the replay check. A rejected resend therefore always keeps the outcome uncertain.
const VERSION_POST_REPLAY_CODES: readonly string[] = [];

/** One version write: create, or correct when `versionId` is set. The body holds no key (the outcome layer adds it). */
export interface VersionCommand {
    key: string;
    versionId?: string;
    body: WithoutKey<RequestSettingsVersionDTO>;
}
const VERSION_TARGET = { command: "version" } as const;
type VersionTarget = typeof VERSION_TARGET;
export type VersionSlot = SettingsSlot<VersionCommand, VersionTarget>;

/** The slot of the version form page. Call it in the component that stays mounted above the terminal reads (FS12). */
export const useParameterVersionSlot = (): VersionSlot => useSettingsAttemptSlot<VersionCommand, VersionTarget>();

/** Create and correct a version. The toast texts are the ones of `ui.md` → States (Success toasts). */
export function useFormParameterVersion(slot: VersionSlot) {
    return useSettingsCommand<VersionCommand, VersionWriteResult, VersionTarget>({
        slot,
        target: VERSION_TARGET,
        postReplayCodes: VERSION_POST_REPLAY_CODES,
        dependents: VERSION_DEPENDENTS,
        execute: (command, idempotency_key) => {
            const body = { ...command.body, idempotency_key };
            return command.versionId
                ? parameterService.updateVersion(command.key, command.versionId, body)
                : parameterService.createVersion(command.key, body);
        },
        successToast: (result, command) =>
            isSettingsChange(result)
                ? { title: "Ajukan Perubahan", message: "Perubahan diajukan" }
                : { title: "Simpan Versi", message: command.versionId ? "Versi dikoreksi" : "Versi dijadwalkan" },
    });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
export interface CancelVersionCommand {
    key: string;
    versionId: string;
    body: WithoutKey<RequestSettingsVersionCancelDTO>;
}
type CancelTarget = { versionId: string };
export type CancelVersionSlot = SettingsSlot<CancelVersionCommand, CancelTarget>;

/** The slot of the version cancel dialog. Call it in the page that stays mounted while the dialog hides (FS12). */
export const useCancelVersionSlot = (): CancelVersionSlot => useSettingsAttemptSlot<CancelVersionCommand, CancelTarget>();

/** Cancel one version. The attempt in the slot belongs to this hook only when it names the same version. */
export function useActionParameterVersion(slot: CancelVersionSlot, versionId: string) {
    return useSettingsCommand<CancelVersionCommand, VersionWriteResult, CancelTarget>({
        slot,
        target: { versionId },
        ownsAttempt: (attempt) => attempt.target.versionId === versionId,
        postReplayCodes: VERSION_POST_REPLAY_CODES,
        dependents: VERSION_DEPENDENTS,
        execute: (command, idempotency_key) =>
            parameterService.cancelVersion(command.key, command.versionId, { ...command.body, idempotency_key }),
        successToast: (result) =>
            isSettingsChange(result)
                ? { title: "Batalkan Versi", message: "Perubahan diajukan" }
                : { title: "Batalkan Versi", message: "Versi dibatalkan" },
    });
}
