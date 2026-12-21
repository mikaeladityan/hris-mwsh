// app/src/lib/store.ts
import { createStore } from "jotai";

/**
 * Single vanilla jotai store shared across the whole app: React components
 * (via <JotaiProvider store={jotaiStore}>), router beforeLoad guards (via
 * RouterContext.store), and the API client bridge. They MUST share one
 * instance so a token set during route bootstrap is visible everywhere.
 */
export const jotaiStore = createStore();
