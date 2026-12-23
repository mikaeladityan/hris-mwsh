import { describe, expect, it } from "vitest";
import type { AttendanceGeofenceVersionDTO } from "@/lib/contract-types";
import {
  EMPTY_ZONE,
  GeofenceVersionFormSchema,
  canCancelVersion,
  toGeofenceVersionCommand,
  type GeofenceVersionFormValues,
} from "@/features/attendance/geofence-form.schema";

const zone = (overrides: Partial<GeofenceVersionFormValues["zones"][number]> = {}) => ({
  name: "Gerbang Utama",
  latitude: -6.2,
  longitude: 106.8,
  radius_m: 100,
  ...overrides,
});
const base = (overrides: Partial<GeofenceVersionFormValues> = {}): GeofenceVersionFormValues => ({
  valid_from: "2027-02-01",
  zones: [zone()],
  ...overrides,
});
const issues = (values: unknown) => {
  const result = GeofenceVersionFormSchema.safeParse(values);
  return result.success ? [] : result.error.issues.map((issue) => ({ path: issue.path.join("."), message: issue.message }));
};

describe("the form of a Versi Titik Absen (BR11, AC12, AC8)", () => {
  it("accepts one valid zone", () => {
    expect(GeofenceVersionFormSchema.safeParse(base()).success).toBe(true);
  });

  it("needs at least one zone and at most 100", () => {
    expect(issues(base({ zones: [] }))).toContainEqual({ path: "zones", message: "Minimal satu titik absen" });
    expect(GeofenceVersionFormSchema.safeParse(base({ zones: Array.from({ length: 100 }, (_, index) => zone({ name: `Titik ${index}` })) })).success).toBe(true);
    expect(issues(base({ zones: Array.from({ length: 101 }, (_, index) => zone({ name: `Titik ${index}` })) }))).toContainEqual({
      path: "zones",
      message: "Maksimal 100 titik absen",
    });
  });

  it("checks the radius at 1 and 10,000 and refuses 0 and 10,001 (AC8)", () => {
    for (const radius of [1, 10000]) expect(GeofenceVersionFormSchema.safeParse(base({ zones: [zone({ radius_m: radius })] })).success).toBe(true);
    for (const radius of [0, 10001]) expect(issues(base({ zones: [zone({ radius_m: radius })] })).map((item) => item.path)).toContain("zones.0.radius_m");
  });

  it("refuses a point outside the globe at the field of the line", () => {
    expect(issues(base({ zones: [zone({ latitude: 91 })] })).map((item) => item.path)).toContain("zones.0.latitude");
    expect(issues(base({ zones: [zone({ longitude: -181 })] })).map((item) => item.path)).toContain("zones.0.longitude");
  });

  it("refuses an empty name and a name used twice, at the second line", () => {
    expect(issues(base({ zones: [zone({ name: "  " })] })).map((item) => item.path)).toContain("zones.0.name");
    expect(issues(base({ zones: [zone(), zone({ latitude: -6.3 })] }))).toContainEqual({
      path: "zones.1.name",
      message: "Nama titik sudah dipakai di versi ini",
    });
  });

  it("needs a start date", () => {
    expect(issues(base({ valid_from: "" })).map((item) => item.path)).toContain("valid_from");
  });

  it("starts a new line with an empty name, a zero point, and no radius", () => {
    expect(EMPTY_ZONE).toEqual({ name: "", latitude: 0, longitude: 0, radius_m: 100 });
  });
});

describe("the converter", () => {
  it("builds the wire command without a key and with only the fields of the contract", () => {
    const parsed = GeofenceVersionFormSchema.parse(base({ zones: [zone({ name: "  Gerbang  " })] }));
    expect(toGeofenceVersionCommand(parsed)).toEqual({
      valid_from: "2027-02-01",
      zones: [{ name: "Gerbang", latitude: -6.2, longitude: 106.8, radius_m: 100 }],
    });
  });
});

const version = (overrides: Partial<AttendanceGeofenceVersionDTO> = {}): AttendanceGeofenceVersionDTO => ({
  id: "11111111-1111-4111-8111-111111111111",
  valid_from: "2027-02-01",
  valid_until: null,
  state: "UPCOMING",
  in_use: false,
  row_version: 1,
  zones: [],
  ...overrides,
});

describe("which versions may be cancelled (AC12)", () => {
  it("only an upcoming version that no punch used", () => {
    expect(canCancelVersion(version())).toBe(true);
    expect(canCancelVersion(version({ in_use: true }))).toBe(false);
    expect(canCancelVersion(version({ state: "ACTIVE" }))).toBe(false);
    expect(canCancelVersion(version({ state: "ENDED" }))).toBe(false);
    expect(canCancelVersion(version({ state: "CANCELLED" }))).toBe(false);
  });
});
