// A logout clears every Cache Storage entry of the origin (attendance BR49, AC72). The app caches no personal data on
// purpose; this is the second line for a cache that an old worker, an extension, or a later change put there. A shared
// phone must show nothing of the earlier account. The step is best effort: it never throws and never blocks the logout.
export async function clearOriginCaches(): Promise<void> {
  // `caches` is undefined in a non-secure context and in some browsers.
  if (typeof caches === "undefined") return;
  try {
    const keys = await caches.keys();
    await Promise.allSettled(keys.map((key) => caches.delete(key)));
  } catch {
    // Cache Storage is not reachable: nothing to clear from here.
  }
}
