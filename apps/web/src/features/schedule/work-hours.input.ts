import type { WorkHoursRequest } from "./work-hours.values";

/** The most groups and targets of one call (the form limits, `work-hours.schema.ts`): a larger body would make the server function call the API many times. */
export const WORK_HOURS_MAX_GROUPS = 10;
export const WORK_HOURS_MAX_TARGETS = 50;

/**
 * The validator of `scheduleWorkHoursFn`. The browser holds the body, so the server checks its shape and its size before it loops over
 * the groups. The API still validates every value of every call. A bad body throws, and the function runs no call.
 */
export function parseWorkHoursInput(data: unknown): WorkHoursRequest {
    const body = typeof data === "object" && data !== null ? (data as Partial<WorkHoursRequest>) : {};
    if (typeof body.form_key !== "string" || body.form_key.length === 0 || body.form_key.length > 64) throw new Error("Invalid work hours request: form_key");
    if (!Array.isArray(body.groups) || body.groups.length === 0 || body.groups.length > WORK_HOURS_MAX_GROUPS) throw new Error("Invalid work hours request: groups");
    for (const group of body.groups) {
        if (typeof group !== "object" || group === null || !Array.isArray(group.assignments) || group.assignments.length > WORK_HOURS_MAX_TARGETS) {
            throw new Error("Invalid work hours request: assignments");
        }
        if (typeof group.group_index !== "number" || !Number.isInteger(group.group_index) || group.group_index < 0 || group.group_index >= WORK_HOURS_MAX_GROUPS) {
            throw new Error("Invalid work hours request: group_index");
        }
    }
    return { form_key: body.form_key, groups: body.groups };
}
