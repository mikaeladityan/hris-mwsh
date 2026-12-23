import { scheduleWorkHoursFn } from "./work-hours.functions";
import type { WorkHoursResult } from "./work-hours.result";
import type { WorkHoursRequest } from "./work-hours.values";

/** Create the patterns and the assignments of the groups in order (BR57). A refused call is a value in the result, not a throw. */
export const saveWorkHours = async (request: WorkHoursRequest): Promise<WorkHoursResult> => scheduleWorkHoursFn({ data: request });
