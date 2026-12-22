import { formatNumber } from "@/lib/utils";

const KIB = 1024;
const MIB = KIB * KIB;

const oneDecimal = (value: number): string =>
  new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 }).format(value);

/** A byte limit for a person: "512 B", "2 KB", "1,5 MB". */
export function formatImportLimit(bytes: number): string {
  if (bytes >= MIB) return `${oneDecimal(bytes / MIB)} MB`;
  if (bytes >= KIB) return `${oneDecimal(bytes / KIB)} KB`;
  return `${bytes} B`;
}

/**
 * The one confirm text of the review step (BR21). The second clause appears only when invalid rows exist.
 * Execute processes the valid rows only.
 */
export function importConfirmText(valid: number, invalid: number): string {
  const first = `Impor ${formatNumber(valid)} baris valid?`;
  return invalid > 0 ? `${first} ${formatNumber(invalid)} baris tidak valid tidak akan diimpor.` : first;
}

/**
 * The client check of a chosen berkas (FF05: UX only, the API checks again). Returns the message, or null when the
 * berkas may go to the upload.
 */
export function csvFileProblem(file: File, maxBytes: number): string | null {
  if (!file.name.toLowerCase().endsWith(".csv")) return "Berkas harus berformat CSV.";
  if (file.size <= 0) return "Berkas kosong. Pilih berkas yang berisi data.";
  if (file.size > maxBytes) return `Berkas melebihi batas ${formatImportLimit(maxBytes)}.`;
  return null;
}

/** The text of an issue code that the module map does not know (DS-W09). */
export const IMPORT_ISSUE_FALLBACK_MESSAGE = "Baris tidak valid. Perbaiki baris ini, lalu unggah ulang.";

const FAILED_INVALID_PAYLOAD = "Data impor tidak valid. Unggah ulang berkas.";
const FAILED_INTERNAL = "Terjadi gangguan pada sistem. Coba lagi. Jika tetap gagal, hubungi administrator.";

/** The cause text of a failed run. An unknown or missing `failed_code` gets the system text. */
export const importFailedText = (failedCode: string | null | undefined): string =>
  failedCode === "INVALID_PAYLOAD" ? FAILED_INVALID_PAYLOAD : FAILED_INTERNAL;

/** The text of the import rate limit (429). The limiter answers in English, so the web maps it (ui.md → Messages). */
export const IMPORT_RATE_LIMIT_MESSAGE = "Terlalu banyak permintaan impor. Tunggu sebentar, lalu coba lagi.";
