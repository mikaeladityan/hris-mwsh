// Local date and time in the time zone of a record or a location, to and from a UTC instant. HR types the time of the
// record zone (WIB, WITA, WIT), and the wire holds an instant (`AttendanceInstant`). The phone zone never counts.
//
// The policy for a zone with a clock change: a wall time that does not exist (the hour of a spring-forward gap) is refused,
// and a wall time that happens twice (the hour of a fall-back) takes the earlier instant. Every accepted result is checked by
// a round trip through the zone, so no instant is returned for a wall time that the zone never showed. The zones of the
// company have no clock change, so for them the result is the plain offset.
import { parseIsoDate } from "@/lib/calendar-date";

const TIME = /^([01]\d|2[0-3]):([0-5]\d)$/;
const DAY_MS = 86_400_000;
const MINUTE_MS = 60_000;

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
  return Date.UTC(local.year, local.month - 1, local.day, local.hour, local.minute) - Math.floor(instantMs / MINUTE_MS) * MINUTE_MS;
}

/** `2027-01-05` + `09:12` in a zone → `2027-01-05T02:12:00.000Z`. `null` for a date, a time, or a wall time that does not exist. */
export function localToInstant(date: string, time: string, timeZone: string): string | null {
  const day = parseIsoDate(date);
  const timeMatch = TIME.exec(time);
  if (!day || !timeMatch) return null;
  const wall = Date.UTC(day.year, day.month - 1, day.day, Number(timeMatch[1]), Number(timeMatch[2]));
  // The offsets on both sides of the wall time: a clock change within a day gives two candidates, else one.
  const candidates = [...new Set([offsetAt(wall - DAY_MS, timeZone), offsetAt(wall + DAY_MS, timeZone)])].map((offset) => wall - offset);
  const exact = candidates.filter((instantMs) => {
    const back = localParts(instantMs, timeZone);
    return back.year === day.year && back.month === day.month && back.day === day.day && back.hour === Number(timeMatch[1]) && back.minute === Number(timeMatch[2]);
  });
  if (exact.length === 0) return null;
  return new Date(Math.min(...exact)).toISOString();
}

/** An instant → the local date and time of the zone. `null` for a missing instant or one that does not parse. */
export function instantToLocal(instant: string | null | undefined, timeZone: string): { date: string; time: string } | null {
  if (!instant) return null;
  const instantMs = Date.parse(instant);
  if (Number.isNaN(instantMs)) return null;
  const local = localParts(instantMs, timeZone);
  const two = (value: number): string => String(value).padStart(2, "0");
  return { date: `${local.year}-${two(local.month)}-${two(local.day)}`, time: `${two(local.hour)}:${two(local.minute)}` };
}
