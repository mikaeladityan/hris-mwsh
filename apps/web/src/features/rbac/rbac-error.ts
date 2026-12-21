export { apiErrorCode } from "@/lib/api-error";

/** 409 code from `PUT /rbac/positions/order` when the Position set changed after the list loaded. */
export const POSITION_ORDER_STALE = "POSITION_ORDER_STALE";
