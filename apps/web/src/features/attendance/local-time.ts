// Local date and time in the time zone of a record or a location, to and from a UTC instant. HR types the time of the
// record zone (WIB, WITA, WIT), and the wire holds an instant (`AttendanceInstant`). The phone zone never counts.
const DATE = /^(\d{4})-(\d{2})-(\d{2})$/;
const TIME = /^([01]\d|2[0-3]):([0-5]\d)$/;

type LocalParts = { year: number; month: number; day: number; hour: number; minute: number };

function localParts(instantMs: number, timeZone: string): LocalParts {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone,
    hourCycle: "h23",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).formatToParts(new Date(instantMs));
  const read = (type: string): number => Number(parts.find((part) => part.type === type)?.value ?? "0");
  return { year: read("year"), month: read("month"), day: read("day"), hour: read("hour"), minute: read("minute") };
}

/** The offset of the zone at an instant, in milliseconds: local wall time minus UTC. */
function offsetAt(instantMs: number, timeZone: string): number {
  const local = localParts(instantMs, timeZone);
  return Date.UTC(local.year, local.month - 1, local.day, local.hour, local.minute) - Math.floor(instantMs / 60_000) * 60_000;
}

/** `2027-01-05` + `09:12` in a zone → `2027-01-05T02:12:00.000Z`. `null` for a date or a time that does not exist. */
export function localToInstant(date: string, time: string, timeZone: string): string | null {
  const dateMatch = DATE.exec(date);
  const timeMatch = TIME.exec(time);
  if (!dateMatch || !timeMatch) return null;
  const [year, month, day] = [Number(dateMatch[1]), Number(dateMatch[2]), Number(dateMatch[3])];
  const wall = Date.UTC(year, month - 1, day, Number(timeMatch[1]), Number(timeMatch[2]));
  if (new Date(wall).getUTCDate() !== day) return null;
  // One pass with the offset at the wall time, one more with the offset at the first result (a zone change near the time).
  const first = wall - offsetAt(wall, timeZone);
  const second = wall - offsetAt(first, timeZone);
  return new Date(second).toISOString();
}

/** An instant → the local date and time of the zone. `null` for a missing instant. */
export function instantToLocal(instant: string | null | undefined, timeZone: string): { date: string; time: string } | null {
  if (!instant) return null;
  const local = localParts(Date.parse(instant), timeZone);
  const two = (value: number): string => String(value).padStart(2, "0");
  return { date: `${local.year}-${two(local.month)}-${two(local.day)}`, time: `${two(local.hour)}:${two(local.minute)}` };
}
