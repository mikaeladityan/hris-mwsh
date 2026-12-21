import { act, cleanup } from "@testing-library/react/pure";
import { afterEach, vi } from "vitest";

const values = new Map<string, string>();

const storage: Storage = {
    get length() {
        return values.size;
    },
    clear: () => values.clear(),
    getItem: (key) => values.get(key) ?? null,
    key: (index) => Array.from(values.keys())[index] ?? null,
    removeItem: (key) => values.delete(key),
    setItem: (key, value) => values.set(key, value),
};

Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: storage,
});

if (typeof window !== "undefined") {
    Object.defineProperty(window, "localStorage", {
        configurable: true,
        value: storage,
    });

    afterEach(async () => {
        cleanup();
        // Radix defers unmount autofocus with setTimeout(0). Finish it while
        // this jsdom realm is still active, before Vitest restores its globals.
        await act(async () => {
            if (vi.isFakeTimers()) {
                await vi.runOnlyPendingTimersAsync();
            } else {
                await new Promise<void>((resolve) => setTimeout(resolve, 0));
            }
        });
    });
}
