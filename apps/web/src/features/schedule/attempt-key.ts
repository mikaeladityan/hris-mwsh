/**
 * The idempotency key of one write attempt (FS10, FS12). The key stays while the payload stays the same, so a resend after a lost answer
 * reuses it and the API replays the first result. A changed payload gets a new key, so the API never sees one key with two bodies
 * (409 `IDEMPOTENCY_KEY_REUSED`). `reset` starts the next attempt after a success. Never one key per click.
 */
export interface AttemptKey {
    keyFor: (payload: unknown) => string;
    reset: () => void;
}

export function newAttemptKey(): AttemptKey {
    let current: { payload: string; key: string } | null = null;
    return {
        keyFor: (payload) => {
            const text = JSON.stringify(payload);
            if (current === null || current.payload !== text) current = { payload: text, key: crypto.randomUUID() };
            return current.key;
        },
        reset: () => {
            current = null;
        },
    };
}
