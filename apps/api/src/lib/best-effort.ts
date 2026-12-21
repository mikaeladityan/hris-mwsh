import { logger } from "./logger.js";

/**
 * Runs work whose failure must not reach the caller, such as an enqueue after a commit (G06).
 * A rejection is logged with its context and swallowed, so a `void` call cannot crash the process.
 */
export async function runBestEffort(
    message: string,
    context: Record<string, unknown>,
    work: () => Promise<unknown>,
): Promise<void> {
    try {
        await work();
    } catch (err) {
        logger.error(message, { ...context, error: err instanceof Error ? err.message : String(err) });
    }
}
