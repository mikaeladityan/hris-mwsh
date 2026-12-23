// The server function of "Atur Jam Kerja" (BR57, N30). It composes the existing pattern and assignment routes in the BFF.
// State-changing: POST at the server function (CSRF in `start.ts`). Each call carries a key that `work-hours.run.ts` derives.
import { createServerFn } from "@tanstack/react-start";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";
import { parseWorkHoursInput } from "./work-hours.input";
import { runWorkHours } from "./work-hours.run";

export const scheduleWorkHoursFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  // The browser sends bodies without keys; the validator checks the shape and the size, the API checks every value.
  .validator(parseWorkHoursInput)
  .handler(({ data, context }) =>
    runWorkHours(
      {
        createPattern: (body) => bffCall(context, "/api/app/schedule/patterns", "post", { body }),
        createAssignment: (body) => bffCall(context, "/api/app/schedule/assignments", "post", { body }),
      },
      data,
    ),
  );
