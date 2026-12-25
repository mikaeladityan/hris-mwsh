import { useEffect, useState } from "react";

/** The longest delay a timer takes: a larger value fires at once. A far deadline waits in several steps. */
const MAX_TIMER_DELAY_MS = 2 ** 31 - 1;

/**
 * The current time, renewed when the next of the given instants passes. A screen that hides or shows a control by the clock
 * (for example `window_start` of an order) then changes without a click or a refetch. Instants in the past are ignored; an
 * invalid text is ignored too. No timer runs when no instant lies ahead.
 */
export function useDeadlineNow(instants: ReadonlyArray<string | null | undefined>): Date {
    const [now, setNow] = useState(() => new Date());
    const key = instants.join("|");
    useEffect(() => {
        const current = Date.now();
        const ahead = instants.map((text) => (text ? Date.parse(text) : Number.NaN)).filter((time) => time > current);
        if (ahead.length === 0) return;
        // One extra millisecond: a timer never fires early, but the clock can read the same millisecond as the instant.
        const delay = Math.min(Math.min(...ahead) - current + 1, MAX_TIMER_DELAY_MS);
        const timer = setTimeout(() => setNow(new Date()), delay);
        return () => clearTimeout(timer);
        // `instants` is read through `key`: a new array with the same texts must not restart the timer.
    }, [key, now]);
    return now;
}
