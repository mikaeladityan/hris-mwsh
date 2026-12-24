import type { ResponseMePrivacyNoticeDTO } from "@/lib/contract-types";

/** True while the employee must acknowledge a notice: the banner shows, and no other strip does (BR31, schedule AC154). */
export function isNoticePending(notice: ResponseMePrivacyNoticeDTO | undefined): notice is ResponseMePrivacyNoticeDTO {
    return notice !== undefined && notice.applicable && notice.required && !notice.compliant;
}
