// BR11, BR12, AC14, AC15: the form values of the leave type page (leave ui.md → Leave types, Forms). Text fields stay text in the
// form; the converters build the wire command. The create command never holds `code` twice and the update never holds `code`.
import { describe, expect, it } from "vitest";
import type { LeaveTypeDTO } from "@/lib/contract-types";
import {
    LeaveTypeFormSchema,
    leaveTypeFormDefaults,
    leaveTypeToFormValues,
    toLeaveTypeCreateCommand,
    toLeaveTypeUpdateCommand,
} from "@/features/leave/leave-type.values";

const TYPE: LeaveTypeDTO = {
    id: "11111111-1111-4111-8111-111111111111",
    code: "cuti_haid",
    name: "Cuti Haid",
    sort_order: 20,
    active: true,
    deducts: "NONE",
    paid: true,
    document_rule: "FROM_NTH_DAY",
    count_basis: "CALENDAR_DAYS",
    allows_half_day: false,
    excuses_attendance: true,
    eligible_gender: "FEMALE",
};

const filled = () => ({ ...leaveTypeFormDefaults(), code: "izin_lain", name: "Izin Lain" });

describe("LeaveTypeFormSchema", () => {
    it("accepts the defaults with a code and a name", () => {
        expect(LeaveTypeFormSchema.safeParse(filled()).success).toBe(true);
    });

    it("refuses an empty code and an empty name at their fields", () => {
        const result = LeaveTypeFormSchema.safeParse({ ...leaveTypeFormDefaults(), code: "", name: "" });
        expect(result.success).toBe(false);
        const paths = result.success ? [] : result.error.issues.map((issue) => issue.path[0]);
        expect(paths).toContain("code");
        expect(paths).toContain("name");
    });

    it("refuses a code over 20 characters (the contract bound)", () => {
        expect(LeaveTypeFormSchema.safeParse({ ...filled(), code: "a".repeat(21) }).success).toBe(false);
    });

    it("accepts a blank order and refuses a decimal, a negative, and a too large order", () => {
        expect(LeaveTypeFormSchema.safeParse({ ...filled(), sort_order: "" }).success).toBe(true);
        expect(LeaveTypeFormSchema.safeParse({ ...filled(), sort_order: "12" }).success).toBe(true);
        for (const bad of ["1.5", "-1", "10000", "abc"]) {
            expect(LeaveTypeFormSchema.safeParse({ ...filled(), sort_order: bad }).success).toBe(false);
        }
    });
});

describe("toLeaveTypeCreateCommand", () => {
    it("omits a blank order and the gender restriction `ALL`", () => {
        expect(toLeaveTypeCreateCommand(LeaveTypeFormSchema.parse(filled()))).toEqual({
            code: "izin_lain",
            name: "Izin Lain",
            deducts: "ANNUAL",
            paid: true,
            document_rule: "NEVER",
            count_basis: "WORK_DAYS",
            allows_half_day: false,
            excuses_attendance: true,
        });
    });

    it("sends the order as a number and the gender `FEMALE`", () => {
        const command = toLeaveTypeCreateCommand(LeaveTypeFormSchema.parse({ ...filled(), sort_order: "30", eligible_gender: "FEMALE" }));
        expect(command.sort_order).toBe(30);
        expect(command.eligible_gender).toBe("FEMALE");
    });
});

describe("leaveTypeToFormValues and toLeaveTypeUpdateCommand", () => {
    it("fills the form from the type: a null gender is `ALL`, the order is text", () => {
        expect(leaveTypeToFormValues({ ...TYPE, eligible_gender: null, sort_order: 7 })).toMatchObject({ eligible_gender: "ALL", sort_order: "7" });
        expect(leaveTypeToFormValues(TYPE)).toMatchObject({ code: "cuti_haid", eligible_gender: "FEMALE", sort_order: "20" });
    });

    it("sends only the changed fields and never `code`", () => {
        const initial = leaveTypeToFormValues(TYPE);
        const command = toLeaveTypeUpdateCommand(LeaveTypeFormSchema.parse({ ...initial, code: "other", name: "Cuti Haid Baru", paid: false }), initial);
        expect(command).toEqual({ name: "Cuti Haid Baru", paid: false });
    });

    it("clears the gender restriction with null", () => {
        const initial = leaveTypeToFormValues(TYPE);
        expect(toLeaveTypeUpdateCommand(LeaveTypeFormSchema.parse({ ...initial, eligible_gender: "ALL" }), initial)).toEqual({ eligible_gender: null });
    });

    it("returns an empty command when nothing changed", () => {
        const initial = leaveTypeToFormValues(TYPE);
        expect(toLeaveTypeUpdateCommand(LeaveTypeFormSchema.parse(initial), initial)).toEqual({});
    });
});
