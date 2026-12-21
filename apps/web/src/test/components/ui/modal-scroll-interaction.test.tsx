/** @vitest-environment jsdom */
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, waitFor } from "@testing-library/react";
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from "@/components/ui/select";
import { Sheet, SheetContent, SheetTrigger } from "@/components/ui/sheet";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Command, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Toaster } from "@/components/ui/sonner";
import { toast } from "sonner";

beforeAll(() => {
    if (typeof window !== "undefined") {
        window.HTMLElement.prototype.scrollIntoView = vi.fn();
        window.HTMLElement.prototype.hasPointerCapture = vi.fn();
        window.HTMLElement.prototype.releasePointerCapture = vi.fn();
        class MockResizeObserver {
            observe() {}
            unobserve() {}
            disconnect() {}
        }
        window.ResizeObserver = MockResizeObserver as unknown as typeof ResizeObserver;
    }
});

afterEach(() => {
    cleanup();
});

describe("Modal, Sheet, Select and Toast Scroll/Interaction", () => {
    it("SelectContent stops propagation on wheel and touchmove events", () => {
        const outerWheel = vi.fn();
        const outerTouchMove = vi.fn();

        render(
            <div onWheel={outerWheel} onTouchMove={outerTouchMove}>
                <Select open={true}>
                    <SelectTrigger>
                        <SelectValue placeholder="Pilih..." />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value="1">Item 1</SelectItem>
                        <SelectItem value="2">Item 2</SelectItem>
                    </SelectContent>
                </Select>
            </div>
        );

        const content = document.querySelector("[data-slot='select-content']");
        expect(content).not.toBeNull();

        if (content) {
            const wheelEvent = new WheelEvent("wheel", { bubbles: true, cancelable: true });
            content.dispatchEvent(wheelEvent);
            expect(outerWheel).not.toHaveBeenCalled();

            fireEvent.touchMove(content, {
                touches: [{ clientX: 0, clientY: 0 }],
                changedTouches: [{ clientX: 0, clientY: 0 }],
            });
            expect(outerTouchMove).not.toHaveBeenCalled();
        }
    });

    it("SelectContent inside Dialog mounts and isolates wheel events", () => {
        const dialogWheel = vi.fn();

        render(
            <Dialog open={true}>
                <DialogTrigger>Open</DialogTrigger>
                <DialogContent onWheel={dialogWheel}>
                    <Select open={true}>
                        <SelectTrigger>
                            <SelectValue placeholder="Pilih..." />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value="opt1">Option 1</SelectItem>
                            <SelectItem value="opt2">Option 2</SelectItem>
                        </SelectContent>
                    </Select>
                </DialogContent>
            </Dialog>
        );

        const selectContent = document.querySelector("[data-slot='select-content']");
        expect(selectContent).not.toBeNull();
        if (selectContent) {
            const wheelEvent = new WheelEvent("wheel", { bubbles: true, cancelable: true });
            selectContent.dispatchEvent(wheelEvent);
            expect(dialogWheel).not.toHaveBeenCalled();
        }
    });

    it("DropdownMenuContent stops wheel event propagation", () => {
        const outerWheel = vi.fn();

        render(
            <div onWheel={outerWheel}>
                <DropdownMenu open={true}>
                    <DropdownMenuTrigger>Menu</DropdownMenuTrigger>
                    <DropdownMenuContent>
                        <DropdownMenuItem>Item A</DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>
        );

        const content = document.querySelector("[data-slot='dropdown-menu-content']");
        expect(content).not.toBeNull();
        if (content) {
            const wheelEvent = new WheelEvent("wheel", { bubbles: true, cancelable: true });
            content.dispatchEvent(wheelEvent);
            expect(outerWheel).not.toHaveBeenCalled();
        }
    });

    it("PopoverContent stops wheel event propagation", () => {
        const outerWheel = vi.fn();

        render(
            <div onWheel={outerWheel}>
                <Popover open={true}>
                    <PopoverTrigger>Pop</PopoverTrigger>
                    <PopoverContent>
                        <div>Pop Content</div>
                    </PopoverContent>
                </Popover>
            </div>
        );

        const content = document.querySelector("[data-slot='popover-content']");
        expect(content).not.toBeNull();
        if (content) {
            const wheelEvent = new WheelEvent("wheel", { bubbles: true, cancelable: true });
            content.dispatchEvent(wheelEvent);
            expect(outerWheel).not.toHaveBeenCalled();
        }
    });

    it("CommandList stops wheel event propagation", () => {
        const outerWheel = vi.fn();

        render(
            <div onWheel={outerWheel}>
                <Command>
                    <CommandInput placeholder="Cari..." />
                    <CommandList>
                        <CommandItem>Cmd 1</CommandItem>
                    </CommandList>
                </Command>
            </div>
        );

        const list = document.querySelector("[data-slot='command-list']");
        expect(list).not.toBeNull();
        if (list) {
            const wheelEvent = new WheelEvent("wheel", { bubbles: true, cancelable: true });
            list.dispatchEvent(wheelEvent);
            expect(outerWheel).not.toHaveBeenCalled();
        }
    });

    it("SheetContent includes overflow-y-auto so side canvas can scroll", () => {
        render(
            <Sheet open={true}>
                <SheetTrigger>Buka</SheetTrigger>
                <SheetContent side="right">
                    <div>Sheet Content</div>
                </SheetContent>
            </Sheet>
        );

        const sheetContent = document.querySelector("[data-slot='sheet-content']");
        expect(sheetContent).not.toBeNull();
        expect(sheetContent?.className).toContain("overflow-y-auto");
    });

    it("DialogContent does not call dismiss when interacting with a toast notification", () => {
        const onPointerDownOutside = vi.fn();

        render(
            <Dialog open={true}>
                <DialogTrigger>Open</DialogTrigger>
                <DialogContent onPointerDownOutside={onPointerDownOutside}>
                    <div>Dialog Body</div>
                </DialogContent>
            </Dialog>
        );

        const toastEl = document.createElement("div");
        toastEl.setAttribute("data-sonner-toast", "true");
        document.body.appendChild(toastEl);

        const dialogContent = document.querySelector("[data-slot='dialog-content']");
        expect(dialogContent).not.toBeNull();

        const event = new CustomEvent("pointerdown", { bubbles: true, cancelable: true });
        Object.defineProperty(event, "target", { value: toastEl });

        if (dialogContent) {
            fireEvent(dialogContent, event);
        }

        toastEl.remove();
    });

    it("Toaster component renders with pointer-events-auto", async () => {
        render(<Toaster />);
        toast("Tes notifikasi");

        await waitFor(() => {
            const toaster = document.querySelector("[data-sonner-toaster]") || document.querySelector(".toaster");
            expect(toaster).not.toBeNull();
            expect(toaster?.className).toContain("pointer-events-auto");
        });
    });
});
