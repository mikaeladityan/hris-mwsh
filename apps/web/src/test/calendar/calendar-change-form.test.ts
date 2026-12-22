// T36: the pure helpers of the request form (calendar/api.md endpoint 9, BR28, BR38; C-AC43, C-AC62).
import { describe, expect, it } from "vitest";
import {
    ChangeFormSchema,
    FIELDS_BY_ACTION,
    ITEM_FIELDS,
    QueryCalendarChangeNewSchema,
    toChangeCommand,
    withoutBlanks,
    type ChangeFormValues,
} from "@/features/calendar/calendar-change-form";

const CAL = "11111111-1111-4111-8111-111111111111";
const ENTRY = "22222222-2222-4222-8222-222222222222";
const TYPE = "33333333-3333-4333-8333-333333333333";

const form = (items: ChangeFormValues["items"]): ChangeFormValues => ({ calendar_id: CAL, reason: "Libur Natal", items });

describe("withoutBlanks", () => {
    it("treats a cleared text, date, or select as not given", () => {
        const [item] = withoutBlanks(form([{ action: "CHANGE", entry_id: ENTRY, name: "", effect: "", day_type_id: "", entry_date: "" } as never])).items;
        expect(item).toEqual({ action: "CHANGE", entry_id: ENTRY });
    });

    it("keeps an empty time: the schema allows it and the converter drops it (BR28)", () => {
        const [item] = withoutBlanks(form([{ action: "ADD", entry_date: "2027-12-25", effect: "OFF", day_type_id: TYPE, name: "Natal", work_from: "" }])).items;
        expect(item?.work_from).toBe("");
    });
});

describe("toChangeCommand", () => {
    it("builds the wire command without a key and without an empty time", () => {
        const command = toChangeCommand(form([{ action: "ADD", entry_date: "2027-12-25", effect: "OFF", day_type_id: TYPE, name: "Natal", work_from: "", work_until: "" }]));
        expect(command).toEqual({
            calendar_id: CAL,
            reason: "Libur Natal",
            items: [{ action: "ADD", entry_date: "2027-12-25", effect: "OFF", day_type_id: TYPE, name: "Natal" }],
        });
        expect("idempotency_key" in command).toBe(false);
    });

    it("keeps the two times of a half day (C-AC43)", () => {
        const command = toChangeCommand(
            form([{ action: "ADD", entry_date: "2027-12-24", effect: "HALF", day_type_id: TYPE, name: "Malam Natal", work_from: "08:00", work_until: "12:00" }]),
        );
        expect(command.items[0]).toMatchObject({ effect: "HALF", work_from: "08:00", work_until: "12:00" });
    });
});

describe("FIELDS_BY_ACTION matches the field table of BR38 (C-AC62)", () => {
    const valid: Record<string, ChangeFormValues["items"][number]> = {
        ADD: { action: "ADD", entry_date: "2027-12-25", effect: "OFF", day_type_id: TYPE, name: "Natal" },
        CHANGE: { action: "CHANGE", entry_id: ENTRY, name: "Natal Baru" },
        MOVE: { action: "MOVE", entry_id: ENTRY, entry_date: "2027-12-26" },
        REMOVE: { action: "REMOVE", entry_id: ENTRY },
    };

    it.each(["ADD", "CHANGE", "MOVE", "REMOVE"] as const)("%s: a row with only its shown fields is valid", (action) => {
        expect(ChangeFormSchema.safeParse(form([valid[action]!])).success).toBe(true);
        for (const field of Object.keys(valid[action]!)) {
            if (field !== "action") expect(FIELDS_BY_ACTION[action] as readonly string[]).toContain(field);
        }
    });

    it.each(["ADD", "CHANGE", "MOVE", "REMOVE"] as const)("%s: every field that the form hides is forbidden by the schema", (action) => {
        const shown = FIELDS_BY_ACTION[action] as readonly string[];
        const sample: Record<string, unknown> = { entry_id: ENTRY, entry_date: "2027-12-25", effect: "OFF", day_type_id: TYPE, name: "X", employee_type_ids: [TYPE] };
        for (const field of ITEM_FIELDS.filter((candidate) => !shown.includes(candidate) && candidate in sample)) {
            const result = ChangeFormSchema.safeParse(form([{ ...valid[action]!, [field]: sample[field] }]));
            expect(result.success, `${action} must refuse ${field}`).toBe(false);
        }
    });
});

describe("the 101st row (C-AC33)", () => {
    it("the schema refuses more than 100 rows", () => {
        const rows = Array.from({ length: 101 }, () => ({ action: "REMOVE" as const, entry_id: ENTRY }));
        const result = ChangeFormSchema.safeParse(form(rows));
        expect(result.success).toBe(false);
        expect(result.error?.issues[0]?.message).toBe("Maksimal 100 item perubahan");
    });
});

describe("QueryCalendarChangeNewSchema", () => {
    it("reads the calendar and the entry that the day table passes", () => {
        expect(QueryCalendarChangeNewSchema.parse({ calendar_id: CAL, entry_id: ENTRY })).toEqual({ calendar_id: CAL, entry_id: ENTRY });
        expect(QueryCalendarChangeNewSchema.safeParse({ calendar_id: "x" }).success).toBe(false);
    });
});
