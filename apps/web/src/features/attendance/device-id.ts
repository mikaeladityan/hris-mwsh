// The random id that this browser keeps for the attendance device check (BR38). It is not a person id and not a secret:
// the server stores only its hash. It is the only value of the module that stays on the phone. Photos, positions, and
// punches are never stored (BR31, BR49).
const STORAGE_KEY = "hris.attendance.device";
const MIN_LENGTH = 16;

const randomId = (): string => crypto.randomUUID().replaceAll("-", "");

let sessionFallback: string | null = null;

/** The device id: 32 hex characters. Storage can be blocked, so the id then lives for this page only. */
export function getDeviceId(): string {
  try {
    const stored = window.localStorage.getItem(STORAGE_KEY);
    if (stored !== null && stored.length >= MIN_LENGTH) return stored;
    const created = randomId();
    window.localStorage.setItem(STORAGE_KEY, created);
    return created;
  } catch {
    sessionFallback ??= randomId();
    return sessionFallback;
  }
}
