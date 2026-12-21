import { describe, expect, test } from "bun:test";
import packageJson from "../../../package.json" with { type: "json" };

describe("K6 script references", () => {
    test("does not expose commands for deleted K6 runners", () => {
        const k6Scripts = Object.keys(packageJson.scripts).filter((script) => script.startsWith("test:k6:"));
        expect(k6Scripts).toEqual([]);
    });
});
