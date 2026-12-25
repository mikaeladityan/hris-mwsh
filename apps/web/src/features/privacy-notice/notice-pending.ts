import type { ResponseMePrivacyNoticeDTO } from "@/lib/contract-types";

/** A notice that the employee must still acknowledge. */
export type PendingPrivacyNotice = ResponseMePrivacyNoticeDTO & { applicable: true; required: true; compliant: false };

/** True while the employee must acknowledge a notice: the banner shows, and no other strip does (BR31, schedule AC154). */
export function isNoticePending(notice: ResponseMePrivacyNoticeDTO | undefined): notice is PendingPrivacyNotice {
    return notice !== undefined && notice.applicable && notice.required && !notice.compliant;
}
