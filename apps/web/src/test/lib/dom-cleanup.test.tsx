// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, test, vi } from "vitest";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";

const onCloseAutoFocus = vi.fn();

describe.sequential("DOM cleanup lifecycle", () => {
    test("mounts a real Radix dialog with deferred focus cleanup", () => {
        render(
            <Dialog open>
                <DialogContent onCloseAutoFocus={onCloseAutoFocus} aria-describedby={undefined}>
                    <DialogTitle>Cleanup regression</DialogTitle>
                </DialogContent>
            </Dialog>,
        );

        expect(screen.getByRole("dialog")).toBeTruthy();
        expect(onCloseAutoFocus).not.toHaveBeenCalled();
    });

    test("finishes deferred focus cleanup before the next test starts", () => {
        expect(screen.queryByRole("dialog")).toBeNull();
        expect(onCloseAutoFocus).toHaveBeenCalledTimes(1);
    });

    test("mounts a dialog while fake timers are active", () => {
        vi.useFakeTimers();
        render(
            <Dialog open>
                <DialogContent onCloseAutoFocus={onCloseAutoFocus} aria-describedby={undefined}>
                    <DialogTitle>Fake timer cleanup regression</DialogTitle>
                </DialogContent>
            </Dialog>,
        );
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    test("finishes deferred focus cleanup with fake timers too", () => {
        try {
            expect(screen.queryByRole("dialog")).toBeNull();
            expect(onCloseAutoFocus).toHaveBeenCalledTimes(2);
        } finally {
            vi.useRealTimers();
        }
    });
});
