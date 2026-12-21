import { createStore } from "jotai";
import { createIsomorphicFn } from "@tanstack/react-start";
import { getRequest } from "@tanstack/react-start/server";

type Store = ReturnType<typeof createStore>;

/**
 * The store of the page. In the browser it is one instance for the whole app: React components (via
 * <JotaiProvider store={jotaiStore}>), router beforeLoad guards (via RouterContext.store), and the API client bridge
 * must share it, so a user set during route bootstrap is visible everywhere.
 *
 * On the server the shell renders per request (ADR 0033 §9, BR16), so one process-wide store would carry the user of
 * one request into the render of the next. There each request gets its own store, keyed by the `Request` object of
 * the current server context. On the server without a request context the store throws; it never returns a shared one.
 * The browser store applies where `window` exists (the browser, the jsdom tests).
 */
const requestOf = createIsomorphicFn()
  .client((): Request | null => null)
  .server((): Request | null => {
    try {
      return getRequest();
    } catch {
      return null;
    }
  });

const browserStore: Store = createStore();
const requestStores = new WeakMap<Request, Store>();

function currentStore(): Store {
  const request = requestOf();
  if (!request) {
    // On the server a process-wide store would be shared by all requests (BR16): refuse it.
    // `window` exists in the browser and in the jsdom tests, where the single store is right.
    if (typeof window === "undefined") throw new Error("The jotai store needs a request context on the server");
    return browserStore;
  }
  let store = requestStores.get(request);
  if (!store) {
    store = createStore();
    requestStores.set(request, store);
  }
  return store;
}

export const jotaiStore: Store = new Proxy(browserStore, {
  get(_target, property) {
    const store = currentStore();
    const value: unknown = Reflect.get(store, property);
    return typeof value === "function" ? value.bind(store) : value;
  },
});
