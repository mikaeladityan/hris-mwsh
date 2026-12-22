import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import {
    RequestCalendarChangeCreateSchema,
    toRequestCalendarChangeCreate,
} from "@hris/shared/calendar/change.schema";
import type { CalendarChangeCommand } from "./use.calendar";

/** URL state of `/calendar/changes/new`: the calendar and the entry that the day table preselects (calendar/ui.md → Detail). */
export const QueryCalendarChangeNewSchema = z.object({
    calendar_id: z.string().uuid().optional(),
    entry_id: z.string().uuid().optional(),
});
export type QueryCalendarChangeNewDTO = z.infer<typeof QueryCalendarChangeNewSchema>;

/** The form schema: the wire schema without the key. The outcome layer adds one `idempotency_key` per attempt (FS10, FS12). */
export const ChangeFormSchema = RequestCalendarChangeCreateSchema.omit({ idempotency_key: true });
export type ChangeFormValues = z.input<typeof ChangeFormSchema>;
export type ChangeItemValues = NonNullable<ChangeFormValues["items"]>[number];

/** A cleared text, date, or select field is "not given", not an empty value: the schema then says "wajib diisi" or accepts it. */
const BLANK_AS_ABSENT = ["entry_id", "entry_date", "day_type_id", "name", "effect"] as const;

export function withoutBlanks(values: ChangeFormValues): ChangeFormValues {
    return {
        ...values,
        items: values.items.map((item) => {
            const next: ChangeItemValues = { ...item };
            for (const key of BLANK_AS_ABSENT) if (next[key] === "") delete next[key];
            return next;
        }),
    };
}

const baseResolver = zodResolver(ChangeFormSchema);
export const changeFormResolver: typeof baseResolver = (values, context, options) => baseResolver(withoutBlanks(values), context, options);

/** The wire command from the form values, without a key. */
export function toChangeCommand(values: ChangeFormValues): CalendarChangeCommand {
    const { idempotency_key, ...command } = toRequestCalendarChangeCreate({ ...ChangeFormSchema.parse(withoutBlanks(values)), idempotency_key: "" });
    void idempotency_key;
    return command;
}

/** The item fields that each action shows (api.md endpoint 9, BR38). Every other field is cleared when the action changes. */
export const FIELDS_BY_ACTION = {
    ADD: ["entry_date", "effect", "day_type_id", "name", "work_from", "work_until", "employee_type_ids"],
    CHANGE: ["entry_id", "effect", "day_type_id", "name", "work_from", "work_until", "employee_type_ids"],
    MOVE: ["entry_id", "entry_date"],
    REMOVE: ["entry_id"],
} as const satisfies Record<ChangeItemValues["action"], readonly (keyof ChangeItemValues)[]>;

export const ITEM_FIELDS = ["entry_id", "entry_date", "effect", "day_type_id", "name", "work_from", "work_until", "employee_type_ids"] as const;
