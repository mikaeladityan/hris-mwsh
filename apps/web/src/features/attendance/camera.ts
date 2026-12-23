// The live camera for the selfie of a punch (BR37, AC49). There is no file input and no gallery: the photo comes from a
// frame of the live preview. It stays in memory and is never stored on the phone.
const MAX_EDGE = 1280;
const QUALITY = 0.8;

export type CameraFailure = "DENIED" | "UNAVAILABLE";

export class CameraError extends Error {
  constructor(public readonly reason: CameraFailure) {
    super(reason);
    this.name = "CameraError";
  }
}

export const CAMERA_TEXT: Record<CameraFailure, string> = {
  DENIED: "Izinkan akses kamera di pengaturan browser.",
  UNAVAILABLE: "Kamera tidak tersedia. Coba lagi.",
};

/** The front camera. A refusal of the person is `DENIED`; every other failure is `UNAVAILABLE`. */
export async function openCamera(): Promise<MediaStream> {
  if (typeof navigator === "undefined" || !navigator.mediaDevices?.getUserMedia) throw new CameraError("UNAVAILABLE");
  try {
    return await navigator.mediaDevices.getUserMedia({ video: { facingMode: "user" }, audio: false });
  } catch (error) {
    const name = error instanceof DOMException ? error.name : "";
    throw new CameraError(name === "NotAllowedError" || name === "SecurityError" ? "DENIED" : "UNAVAILABLE");
  }
}

export function closeCamera(stream: MediaStream | null): void {
  stream?.getTracks().forEach((track) => track.stop());
}

/** One JPEG frame of the preview, scaled to a long edge of 1,280 px so it stays below the 2 MiB limit of the API. */
export function captureFrame(video: HTMLVideoElement): Promise<File> {
  const width = video.videoWidth;
  const height = video.videoHeight;
  if (width === 0 || height === 0) return Promise.reject(new CameraError("UNAVAILABLE"));
  const scale = Math.min(1, MAX_EDGE / Math.max(width, height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(width * scale);
  canvas.height = Math.round(height * scale);
  const context = canvas.getContext("2d");
  if (!context) return Promise.reject(new CameraError("UNAVAILABLE"));
  context.drawImage(video, 0, 0, canvas.width, canvas.height);
  return new Promise((resolve, reject) => {
    canvas.toBlob(
      (blob) => (blob ? resolve(new File([blob], "selfie.jpg", { type: "image/jpeg" })) : reject(new CameraError("UNAVAILABLE"))),
      "image/jpeg",
      QUALITY,
    );
  });
}
