// BR31, schedule AC154: the predicate that decides whether the banner shows.
import { describe, expect, it } from "vitest";
import { isNoticePending } from "@/features/privacy-notice/notice-pending";
import { noticeOf } from "../home/home.fixtures";

describe("isNoticePending", () => {
    it("is true only for an applicable, required, and not compliant notice", () => {
        expect(isNoticePending(noticeOf({ compliant: false }))).toBe(true);
        expect(isNoticePending(noticeOf({ compliant: true }))).toBe(false);
        expect(isNoticePending(noticeOf({ compliant: false, required: false }))).toBe(false);
        expect(isNoticePending(noticeOf({ compliant: false, applicable: false }))).toBe(false);
        expect(isNoticePending(undefined)).toBe(false);
    });

    it("keeps a compliant notice as a notice in the false branch (type narrowing)", () => {
        const notice = noticeOf({ compliant: true });
        if (!isNoticePending(notice)) {
            // The false branch must still type the notice as the DTO, not as `never`.
            expect(notice.compliant).toBe(true);
        } else {
            throw new Error("A compliant notice is not pending.");
        }
    });
});
