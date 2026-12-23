import { COMMON_IMPORT_ISSUE_MESSAGES } from "@/components/import/import-error-messages";
import type { SettingsImportListDTO } from "@/lib/contract-types";

export interface ImportListConfig {
  /** The object name of the title "Impor <Objek>" and of the back link (the same names as the tabs). */
  object: string;
  /** The hint above the file chooser (`ui.md` → Import page). */
  hint: string | null;
  /** The required columns of the header row, in file order (`api.md` → Import columns). */
  requiredHeaders: readonly string[];
}

const REFERENCE_HEADERS = ["code", "name"] as const;

/** One entry per importable list. The object names equal `MASTER_DATA_CONFIG` of the list tabs. */
export const IMPORT_LIST_CONFIG: Record<SettingsImportListDTO, ImportListConfig> = {
  companies: { object: "Perusahaan", hint: null, requiredHeaders: ["code", "legal_name"] },
  locations: {
    object: "Lokasi",
    hint: "Impor Perusahaan dan Tipe Lokasi lebih dulu.",
    requiredHeaders: ["company_code", "code", "name", "location_type_code", "time_zone"],
  },
  "location-types": { object: "Tipe Lokasi", hint: null, requiredHeaders: REFERENCE_HEADERS },
  "employee-types": { object: "Tipe Karyawan", hint: null, requiredHeaders: REFERENCE_HEADERS },
  "work-arrangements": { object: "Mode Kerja", hint: null, requiredHeaders: REFERENCE_HEADERS },
  "assignment-types": { object: "Tipe Penempatan", hint: null, requiredHeaders: REFERENCE_HEADERS },
  "status-change-reasons": { object: "Alasan Perubahan Status", hint: null, requiredHeaders: REFERENCE_HEADERS },
};

/** Column name to the label of the sample and issue tables. */
export const IMPORT_COLUMN_LABELS: Readonly<Record<string, string>> = {
  code: "Kode",
  legal_name: "Nama Resmi",
  company_code: "Kode Perusahaan",
  name: "Nama",
  location_type_code: "Kode Tipe Lokasi",
  time_zone: "Zona Waktu",
  sort_order: "Urutan",
};

/**
 * The text of an issue code. Only the codes that the docs define are here; a code of the API that is not
 * listed shows the platform fallback text (DS-W09).
 */
export const IMPORT_ISSUE_MESSAGES: Readonly<Record<string, string>> = { ...COMMON_IMPORT_ISSUE_MESSAGES };

/** The notice after an `assignment-types` import that created records (BR58, organization BR2). */
export const ASSIGNMENT_TYPE_NOTICE = "Tipe penempatan baru belum bisa dipakai sampai prioritasnya diisi di Pengaturan.";
