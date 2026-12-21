import { useRef } from "react";

/**
 * Wraps an async action so that a call made while the previous one still runs does nothing.
 * The flag is set before the action starts and cleared when it settles, so a retry after a failure works.
 * Use it for a submit or a bulk write: a second click before the next render must not send a second request.
 */
export function useSingleFlight<Args extends unknown[]>(action: (...args: Args) => Promise<void>) {
  const running = useRef(false);
  return async (...args: Args): Promise<void> => {
    if (running.current) return;
    running.current = true;
    try {
      await action(...args);
    } finally {
      running.current = false;
    }
  };
}
