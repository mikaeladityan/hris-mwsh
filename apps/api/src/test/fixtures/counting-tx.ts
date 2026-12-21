// Statement counter for N+1 guards (D09, T09). It wraps a transaction client and counts each call it
// makes, including the calls on nested model delegates. The count must not depend on the number of rows.
export const countingTx = <T extends object>(target: T, onCall: () => void): T =>
    new Proxy(target, {
        get(obj, key) {
            const value: unknown = Reflect.get(obj, key, obj);
            if (typeof value === "function") return (...args: unknown[]) => { onCall(); return Reflect.apply(value, obj, args); };
            return typeof value === "object" && value !== null ? countingTx(value, onCall) : value;
        },
    });
