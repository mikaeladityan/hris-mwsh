import { useEffect, useMemo, useState } from "react";

/** The longest delay a timer takes: a larger value fires at once. A far deadline waits in several steps. */
const MAX_TIMER_DELAY_MS = 2 ** 31 - 1;

/**
 * The current time, renewed when the next of the given instants passes. A screen that hides or shows a control by the clock
 * (for example `window_start` of an order) then changes without a click or a refetch. The time is read again when the instants
 * change, so an instant that passed while the data loaded counts at once. An instant that passes between the render and the
 * effect renders again at once. An invalid text is ignored. No timer runs when no instant lies ahead.
 */
export function useDeadlineNow(instants: ReadonlyArray<string | null | undefined>): Date {
    const [tick, setTick] = useState(0);
    const key = instants.join("|");
    // A new Date only after a tick or a change of the instants: a stable value for the effects of the caller.
    // eslint-disable-next-line react-hooks/exhaustive-deps, react-hooks/purity
    const now = useMemo(() => new Date(), [tick, key]);
    useEffect(() => {
        const current = Date.now();
        const times = instants.map((text) => (text ? Date.parse(text) : Number.NaN)).filter((time) => !Number.isNaN(time));
        const missed = times.some((time) => time > now.getTime() && time <= current);
        const ahead = times.filter((time) => time > current);
        if (!missed && ahead.length === 0) return;
        // One extra millisecond: a timer never fires early, but the clock can read the same millisecond as the instant.
        const delay = missed ? 0 : Math.min(Math.min(...ahead) - current + 1, MAX_TIMER_DELAY_MS);
        const timer = setTimeout(() => setTick((value) => value + 1), delay);
        return () => clearTimeout(timer);
        // `instants` is read through `key`: a new array with the same texts must not restart the timer.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [key, now]);
    return now;
}
