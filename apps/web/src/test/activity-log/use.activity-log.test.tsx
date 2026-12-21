/** @vitest-environment jsdom */
import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const navigate = vi.fn();
let routeSearch: Record<string, unknown> = {};

vi.mock("@tanstack/react-router", () => ({
    useNavigate: () => navigate,
    useSearch: () => routeSearch,
}));

import { useActivityLogTableState } from "@/features/activity-log/use.activity-log";

describe("useActivityLogTableState", () => {
    afterEach(() => {
        vi.useRealTimers();
        navigate.mockReset();
        routeSearch = {};
    });

    it("debounces text search before patching the route search", () => {
        vi.useFakeTimers();
        const { result } = renderHook(() => useActivityLogTableState());
        navigate.mockReset();

        act(() => result.current.setSearch("login"));
        expect(navigate).not.toHaveBeenCalled();

        act(() => vi.advanceTimersByTime(499));
        expect(navigate).not.toHaveBeenCalled();

        act(() => vi.advanceTimersByTime(1));
        expect(navigate).toHaveBeenCalledWith(expect.objectContaining({ search: expect.any(Function) }));
    });

    it("builds query params from URL-backed pagination and filters", () => {
        routeSearch = { page: 2, take: 50, search: "login", activity: "LOGIN" };
        const { result } = renderHook(() => useActivityLogTableState());

        expect(result.current.queryParams).toEqual({
            page: 2,
            take: 50,
            search: "login",
            activity: "LOGIN",
        });
    });
});
