import type { Option } from "@/components/ui/form/select";

/** The Indonesian zones come first, with their local name (`ui.md` → Master data panel). */
const INDONESIAN_ZONES: readonly { value: string; label: string }[] = [
    { value: "Asia/Jakarta", label: "Asia/Jakarta (WIB)" },
    { value: "Asia/Pontianak", label: "Asia/Pontianak (WIB)" },
    { value: "Asia/Makassar", label: "Asia/Makassar (WITA)" },
    { value: "Asia/Jayapura", label: "Asia/Jayapura (WIT)" },
];

// The API accepts `Area/Location` names only (`TimeZoneSchema`): a bare name such as `UTC` is not offered.
const hasArea = (zone: string) => zone.includes("/");

/** Zones for the "Zona Waktu" select: Indonesia first, then every other IANA zone of the runtime. */
export function timeZoneOptions(): Option[] {
    const first = new Set(INDONESIAN_ZONES.map((zone) => zone.value));
    const others = Intl.supportedValuesOf("timeZone").filter((zone) => hasArea(zone) && !first.has(zone));
    return [
        ...INDONESIAN_ZONES.map((zone) => ({ ...zone, group: "Indonesia" })),
        ...others.map((zone) => ({ value: zone, label: zone, group: "Lainnya" })),
    ];
}
