import type { WorkHoursRequest } from "./work-hours.values";

// The answer of the quick form "Atur Jam Kerja" (BR57). Isomorphic: the server function builds it, the page reads it.

export interface WorkHoursFailure {
    status: number;
    code?: string;
    message: string;
}

export type WorkHoursTargetResult = { target_id: string | null } & ({ ok: true; assignment_id: string } | ({ ok: false } & WorkHoursFailure));
export type WorkHoursPatternResult = { ok: true; pattern_id: string } | ({ ok: false } & WorkHoursFailure);

export interface WorkHoursGroupResult {
    group_index: number;
    pattern: WorkHoursPatternResult;
    targets: WorkHoursTargetResult[];
}

export interface WorkHoursResult {
    groups: WorkHoursGroupResult[];
}

/** Every target of every group was created. */
export const allCreated = (result: WorkHoursResult): boolean => result.groups.every((group) => group.pattern.ok && group.targets.every((target) => target.ok));

/** The result after a retry: the new answers replace the old ones of the same group and target. */
export function mergeResults(previous: WorkHoursResult, next: WorkHoursResult): WorkHoursResult {
    const groups = previous.groups.map((group) => {
        const update = next.groups.find((entry) => entry.group_index === group.group_index);
        if (!update) return group;
        const targets = group.targets.map((target) => update.targets.find((entry) => entry.target_id === target.target_id) ?? target);
        return { group_index: group.group_index, pattern: update.pattern, targets };
    });
    return { groups };
}

/** The sentence for a refused call (DS-W03): the cause and the next step. */
export function failureText(failure: WorkHoursFailure, groupName: string): string {
    if (failure.code === "ASSIGNMENT_OVERLAP") {
        return `Penetapan untuk "${groupName}" tidak dapat dibuat karena periodenya bertabrakan. Ubah tanggal mulai, lalu coba lagi.`;
    }
    return failure.message;
}

/** The request for `Coba Lagi untuk yang Gagal`: only the failed targets, and the id of each pattern that exists (AC124). */
export function retryRequest(request: WorkHoursRequest, previous: WorkHoursResult): WorkHoursRequest {
    const groups = request.groups.flatMap((group) => {
        const before = previous.groups.find((entry) => entry.group_index === group.group_index);
        if (!before) return [group];
        const failed = new Set(before.targets.filter((target) => !target.ok).map((target) => target.target_id));
        if (failed.size === 0) return [];
        return [
            {
                ...group,
                pattern_id: before.pattern.ok ? before.pattern.pattern_id : null,
                assignments: group.assignments.filter(({ target_id }) => failed.has(target_id)),
            },
        ];
    });
    return { form_key: request.form_key, groups };
}
