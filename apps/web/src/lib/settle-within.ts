// A time limit for a best-effort step that must never hold a flow (logout, BR40). Isomorphic: no server import.

/**
 * Resolves when `work` settles or `ms` pass, whichever comes first. It never rejects and leaves no timer.
 * The work itself is not cancelled: only the wait ends.
 */
export async function settleWithin(work: Promise<unknown>, ms: number): Promise<void> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const budget = new Promise<void>((resolve) => {
    timer = setTimeout(resolve, ms);
  });
  try {
    await Promise.race([work.then(() => undefined, () => undefined), budget]);
  } finally {
    clearTimeout(timer);
  }
}
