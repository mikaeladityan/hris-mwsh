import { createHash } from "node:crypto";
import type { BffResult } from "@/lib/bff-result";
import type { RequestScheduleAssignmentCreateDTO, RequestSchedulePatternCreateDTO } from "@/lib/contract-types";
import type { WorkHoursFailure, WorkHoursGroupResult, WorkHoursResult, WorkHoursTargetResult } from "./work-hours.result";
import type { WorkHoursGroupRequest, WorkHoursRequest } from "./work-hours.values";

// The server side of "Atur Jam Kerja" (BR57, N30). It calls the existing pattern and assignment routes in order. The key
// of each call comes from the form key, the group, the step, and the body, so a retry of the same body sends the same
// key (the API replays the first answer) and a changed body gets a new key (no `IDEMPOTENCY_KEY_REUSED`). Server code only:
// it uses `node:crypto`, and only the server function file imports it.

/** A UUID v4 shaped key from a hash. Stable for the same parts. */
export function deriveKey(...parts: readonly string[]): string {
    const hex = createHash("sha256").update(parts.join("\u0000")).digest("hex");
    const variant = ((Number.parseInt(hex.charAt(16), 16) & 0x3) | 0x8).toString(16);
    return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-4${hex.slice(13, 16)}-${variant}${hex.slice(17, 20)}-${hex.slice(20, 32)}`;
}

export interface WorkHoursCalls {
    createPattern: (body: RequestSchedulePatternCreateDTO) => Promise<BffResult<{ id: string }>>;
    createAssignment: (body: RequestScheduleAssignmentCreateDTO) => Promise<BffResult<{ id: string }>>;
}

const failureOf = (result: Extract<BffResult<unknown>, { ok: false }>): WorkHoursFailure => {
    const body = result.body;
    const code = typeof body === "object" && body !== null && !Array.isArray(body) && typeof body.code === "string" ? body.code : undefined;
    return { status: result.status, message: result.message, ...(code ? { code } : {}) };
};

async function runGroup(calls: WorkHoursCalls, formKey: string, group: WorkHoursGroupRequest): Promise<WorkHoursGroupResult> {
    const index = String(group.group_index);
    let patternId = group.pattern_id;
    if (patternId === null) {
        const key = deriveKey(formKey, index, "pattern", JSON.stringify(group.pattern));
        const created = await calls.createPattern({ ...group.pattern, idempotency_key: key });
        if (!created.ok) {
            // No pattern: no assignment can follow. Every target shows the same cause.
            const failure = failureOf(created);
            return {
                group_index: group.group_index,
                pattern: { ok: false, ...failure },
                targets: group.assignments.map(({ target_id }) => ({ target_id, ok: false, ...failure })),
            };
        }
        patternId = created.data.id;
    }
    const targets: WorkHoursTargetResult[] = [];
    for (const { target_id, body } of group.assignments) {
        const key = deriveKey(formKey, index, "assignment", patternId, target_id ?? "company", JSON.stringify(body));
        const created = await calls.createAssignment({ ...body, pattern_id: patternId, idempotency_key: key });
        targets.push(created.ok ? { target_id, ok: true, assignment_id: created.data.id } : { target_id, ok: false, ...failureOf(created) });
    }
    return { group_index: group.group_index, pattern: { ok: true, pattern_id: patternId }, targets };
}

/** Run the groups one after another. A failed call never stops the other groups (AC124). */
export async function runWorkHours(calls: WorkHoursCalls, request: WorkHoursRequest): Promise<WorkHoursResult> {
    const groups: WorkHoursGroupResult[] = [];
    for (const group of request.groups) groups.push(await runGroup(calls, request.form_key, group));
    return { groups };
}
