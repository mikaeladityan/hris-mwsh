import { QUIET_HOURS_TIME_ZONE_PATTERN } from "@hris/shared/settings/quiet-hours.schema";
import { timeZoneOptions } from "../master-data/time-zones";

/** Zone names without an area that the host tzdata knows. The picker suggests them after the area zones (BR50, AC95). */
const AREA_LESS_ZONES = ["UTC", "EST5EDT", "CST6CDT", "MST7MDT", "PST8PDT"] as const;

/**
 * The suggestions of the zone picker: the zones of the location form (Indonesia first), then the area-less names at the end.
 * The location form keeps its own list, because a location zone must have an area.
 */
export function quietHoursZoneOptions(): { value: string; label: string }[] {
    return [
        ...timeZoneOptions().map((option) => ({ value: String(option.value), label: option.label })),
        ...AREA_LESS_ZONES.map((zone) => ({ value: zone, label: zone })),
    ];
}

/**
 * Free entry: a typed name may become the value when it matches the schema pattern and is not `Local`.
 * The server loads the name and decides (BR50, BR60).
 */
export function canUseZoneName(text: string): boolean {
    const name = text.trim();
    return name.length <= 64 && QUIET_HOURS_TIME_ZONE_PATTERN.test(name) && name.toLowerCase() !== "local";
}
