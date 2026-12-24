/** @vitest-environment jsdom */
// schedule AC167: a panel that slides out keeps the content that it had while it was open.
import { renderHook } from "@testing-library/react";
import { expect, it } from "vitest";
import { useLastValue } from "@/hooks/use-last-value";

it("keeps the last value after null, and takes the next one at once", () => {
    const { result, rerender } = renderHook(({ value }: { value: string | null }) => useLastValue(value), { initialProps: { value: null as string | null } });
    expect(result.current).toBeNull();
    rerender({ value: "a" });
    expect(result.current).toBe("a");
    rerender({ value: null });
    expect(result.current).toBe("a");
    rerender({ value: "b" });
    expect(result.current).toBe("b");
});
