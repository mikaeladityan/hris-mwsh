// Router state that the create page sets for the navigation to the new detail (EA-AC1). It lives in the history entry of
// that one navigation, so a later open of the detail from the list, or a tab change, carries no flag. It holds no data.

/** The state of the navigation that follows a successful create. */
export const ACCOUNT_CREATED_STATE = { accountCreated: true } as const;

/** True when the history state of the page is the one that a successful create set. */
export const isAccountCreatedState = (state: unknown): boolean =>
    typeof state === "object" && state !== null && "accountCreated" in state && state.accountCreated === true;
