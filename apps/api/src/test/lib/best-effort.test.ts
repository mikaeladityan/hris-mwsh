import { describe, test, expect, afterEach, spyOn } from "bun:test";
import { logger } from "../../lib/logger.js";
import { runBestEffort } from "../../lib/best-effort.js";

const errorSpy = spyOn(logger, "error");
errorSpy.mockImplementation(() => logger);

// winston types `error` with a one-argument overload last, so read the recorded call as (message, meta).
const firstCall = (): unknown => errorSpy.mock.calls[0];

afterEach(() => errorSpy.mockClear());

describe("runBestEffort", () => {
    test("resolves and logs the message, context, and error when work rejects", async () => {
        await expect(
            runBestEffort("enqueue failed", { jobId: "j1" }, async () => { throw new Error("boom"); }),
        ).resolves.toBeUndefined();
        expect(errorSpy).toHaveBeenCalledTimes(1);
        expect(firstCall()).toEqual(["enqueue failed", { jobId: "j1", error: "boom" }]);
    });

    test("logs a non-Error rejection as a string", async () => {
        await runBestEffort("enqueue failed", {}, () => Promise.reject("plain text"));
        expect(firstCall()).toEqual(["enqueue failed", { error: "plain text" }]);
    });

    test("runs the work and logs nothing on success", async () => {
        let ran = false;
        await runBestEffort("enqueue failed", {}, async () => { ran = true; });
        expect(ran).toBe(true);
        expect(errorSpy).not.toHaveBeenCalled();
    });
});
