// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { isEditableTarget } from "@/lib/keyboard";

describe("editable shortcut targets", () => {
    it.each(["input", "textarea", "select"])("recognizes %s", tag => {
        expect(isEditableTarget(document.createElement(tag))).toBe(true);
    });
    it("recognizes inherited content editing", () => {
        const child = document.createElement("span");
        Object.defineProperty(child, "isContentEditable", { value: true });
        expect(isEditableTarget(child)).toBe(true);
    });
    it("allows noneditable controls and non-element event targets", () => {
        for (const target of [null, window, document, document.createElement("button"), document.createElement("div")]) {
            expect(isEditableTarget(target)).toBe(false);
        }
    });
});
