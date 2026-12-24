import { QUIET_HOURS_KEY } from "@hris/shared/settings/quiet-hours.schema";
import { nextListPage } from "@hris/shared/lib/boundary";
import type { ResponseSettingsImpactDTO, ResponseSettingsVersionDTO } from "@/lib/contract-types";
import * as parameterService from "../parameter/parameter.service";
import { parseQuietHoursValue, type QuietHoursValue } from "./quiet-hours.labels";

/** Page size of the scheduled versions (`ui.md` → Quiet hours page, "Versi berikutnya"). */
export const QUIET_HOURS_SCHEDULED_TAKE = 100;

export interface QuietHoursSummary {
    /** The value of the version with the status Berlaku, or `null` when none exists or it breaks the rules. */
    current: QuietHoursValue | null;
    /** True when an effective version exists but its value breaks the rules: the worker ignores it (AC84). */
    currentInvalid: boolean;
    /** The earliest scheduled version, or `null` when none exists. A `null` value means the value breaks the rules. */
    next: { effective_from: string; value: QuietHoursValue | null } | null;
}

const GLOBAL = { scope_level: "global" } as const;

/**
 * The summary of the page: the effective version and the earliest scheduled version of the global scope (AC84, AC94).
 * The list is ordered by `effective_from` descending, so it reads every page of the scheduled versions and keeps the
 * smallest date.
 */
export async function loadSummary(take: number = QUIET_HOURS_SCHEDULED_TAKE): Promise<QuietHoursSummary> {
    const effective = await parameterService.listVersions(QUIET_HOURS_KEY, { ...GLOBAL, status: "effective", page: 1, take: 1 });
    const scheduled: ResponseSettingsVersionDTO[] = [];
    let pageNo: number | undefined = 1;
    while (pageNo !== undefined) {
        const answer = await parameterService.listVersions(QUIET_HOURS_KEY, { ...GLOBAL, status: "scheduled", page: pageNo, take });
        scheduled.push(...answer.items);
        pageNo = nextListPage(answer);
    }
    const earliest = scheduled.reduce<ResponseSettingsVersionDTO | null>(
        (best, version) => (best === null || version.effective_from < best.effective_from ? version : best),
        null,
    );
    const first = effective.items[0];
    const current = first ? parseQuietHoursValue(first.value) : null;
    return {
        current,
        currentInvalid: first !== undefined && current === null,
        next: earliest ? { effective_from: earliest.effective_from, value: parseQuietHoursValue(earliest.value) } : null,
    };
}

/** The versions that a change from this date ends or replaces (AC96). Gate `settings:manage`. */
export const impact = (effectiveFrom: string): Promise<ResponseSettingsImpactDTO> =>
    parameterService.impact(QUIET_HOURS_KEY, { ...GLOBAL, effective_from: effectiveFrom });
