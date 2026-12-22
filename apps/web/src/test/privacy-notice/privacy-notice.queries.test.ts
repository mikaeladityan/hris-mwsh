import { describe, expect, it } from "vitest";
import { PRIVACY_NOTICE_KEY, privacyNoticeQueries } from "@/features/privacy-notice/privacy-notice.queries";
import { PRIVACY_NOTICE_LIST_TAKE } from "@/features/privacy-notice/use.privacy-notice";

const ID = "11111111-1111-4111-8111-111111111111";
const STALE = 30_000;

describe("privacyNoticeQueries keys and staleTime (ui.md → List loading mode)", () => {
    it("every query key nests under the feature root", () => {
        for (const options of [privacyNoticeQueries.list({}), privacyNoticeQueries.detail(ID), privacyNoticeQueries.mine()]) {
            expect(options.queryKey[0]).toBe(PRIVACY_NOTICE_KEY[0]);
        }
    });

    it("the list is paged 20, keeps its params in the key, and has staleTime 30 s (P-AC1)", () => {
        expect(PRIVACY_NOTICE_LIST_TAKE).toBe(20);
        const first = privacyNoticeQueries.list({ page: 1, take: PRIVACY_NOTICE_LIST_TAKE });
        const second = privacyNoticeQueries.list({ page: 2, take: PRIVACY_NOTICE_LIST_TAKE });
        expect(first.queryKey).not.toEqual(second.queryKey);
        expect(first.staleTime).toBe(STALE);
    });

    it("a filter splits the list key (P-AC11)", () => {
        expect(privacyNoticeQueries.list({ scope: "waiting_me" }).queryKey).not.toEqual(privacyNoticeQueries.list({ scope: "all" }).queryKey);
    });

    it("the version with its steps and history is one full read with staleTime 30 s (P-AC33)", () => {
        const options = privacyNoticeQueries.detail(ID);
        expect(options.queryKey).toEqual([...PRIVACY_NOTICE_KEY, "detail", ID]);
        expect(options.staleTime).toBe(STALE);
        expect(privacyNoticeQueries.detail("other").queryKey).not.toEqual(options.queryKey);
    });

    it("the employee status has its own key under the root, so a save marks it stale", () => {
        expect(privacyNoticeQueries.mine().queryKey).toEqual([...PRIVACY_NOTICE_KEY, "me"]);
    });
});
