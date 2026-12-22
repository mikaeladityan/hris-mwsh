// The server function of "Atur Jam Kerja" (BR57, N30). It composes the existing pattern and assignment routes in the BFF.
// State-changing: POST at the server function (CSRF in `start.ts`). Each call carries a key that `work-hours.run.ts` derives.
import { createServerFn } from "@tanstack/react-start";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";
import { runWorkHours } from "./work-hours.run";
import type { WorkHoursRequest } from "./work-hours.values";

/** The browser sends bodies without keys; the API checks every value, so the validator keeps only the known fields. */
const workHoursInput = (data: WorkHoursRequest): WorkHoursRequest => ({ form_key: data.form_key, groups: data.groups });

export const scheduleWorkHoursFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(workHoursInput)
  .handler(({ data, context }) =>
    runWorkHours(
      {
        createPattern: (body) => bffCall(context, "/api/app/schedule/patterns", "post", { body }),
        createAssignment: (body) => bffCall(context, "/api/app/schedule/assignments", "post", { body }),
      },
      data,
    ),
  );
