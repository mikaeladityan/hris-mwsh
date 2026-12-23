// The browser position for a punch (BR6, BR36). The screen reads it after it has the challenge. The reading stays in memory.
export type PositionReading = {
  latitude: number;
  longitude: number;
  accuracy_m: number;
  /** The time that the device reports for the reading, as an instant (BR36). The server time stays the punch time. */
  position_at: string;
};

export type PositionFailure = "DENIED" | "UNAVAILABLE";

export class PositionError extends Error {
  constructor(public readonly reason: PositionFailure) {
    super(reason);
    this.name = "PositionError";
  }
}

const OPTIONS: PositionOptions = { enableHighAccuracy: true, timeout: 15_000, maximumAge: 0 };

export function readPosition(): Promise<PositionReading> {
  return new Promise((resolve, reject) => {
    if (typeof navigator === "undefined" || !("geolocation" in navigator)) {
      reject(new PositionError("UNAVAILABLE"));
      return;
    }
    navigator.geolocation.getCurrentPosition(
      (position) =>
        resolve({
          latitude: position.coords.latitude,
          longitude: position.coords.longitude,
          accuracy_m: position.coords.accuracy,
          position_at: new Date(position.timestamp).toISOString(),
        }),
      (error) => reject(new PositionError(error.code === error.PERMISSION_DENIED ? "DENIED" : "UNAVAILABLE")),
      OPTIONS,
    );
  });
}

export const POSITION_TEXT: Record<PositionFailure, string> = {
  DENIED: "Izinkan akses lokasi di pengaturan browser.",
  UNAVAILABLE: "Lokasi belum terbaca. Coba lagi.",
};
