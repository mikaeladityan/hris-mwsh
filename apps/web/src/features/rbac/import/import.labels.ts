import { COMMON_IMPORT_ISSUE_MESSAGES } from "@/components/import/import-error-messages";
import type { RbacImportTarget } from "./import.rules";

export interface RbacImportConfig {
  /** The object name of the title "Impor <Objek>". */
  object: string;
  /** The hint above the file chooser (`ui.md` → Import). */
  hint: string;
  /** The required columns of the header row (`api.md` → Import columns). */
  requiredHeaders: readonly string[];
  /** The file name of the template download. */
  templateFilename: string;
}

export const RBAC_IMPORT_CONFIG: Record<RbacImportTarget, RbacImportConfig> = {
  divisions: {
    object: "Divisi",
    hint: "Induk ditulis dengan jalur nama, misalnya Operasi > Gudang. Induk boleh dibuat di file yang sama.",
    requiredHeaders: ["name"],
    templateFilename: "template-impor-divisi.csv",
  },
  positions: {
    object: "Posisi",
    hint: "Urutan baris menjadi urutan peringkat setelah posisi yang ada.",
    requiredHeaders: ["name"],
    templateFilename: "template-impor-posisi.csv",
  },
};

/** Column name to the label of the sample and issue tables (`ui.md` → Import). */
export const RBAC_IMPORT_COLUMN_LABELS: Readonly<Record<string, string>> = {
  name: "Nama",
  parent_path: "Induk",
  is_cross_division: "Lintas Divisi",
};

/** The one line that replaces the mode radio: these imports only create (BR10). */
export const RBAC_IMPORT_SKIP_LINE = "Data yang sudah ada dilewati.";

/**
 * The text of an issue code. `PARENT_CYCLE` is the cycle error of AC16; the code name follows the design and is
 * confirmed against the API when the `be` track lands. A code that is not listed shows the platform fallback text (DS-W09).
 */
export const RBAC_IMPORT_ISSUE_MESSAGES: Readonly<Record<string, string>> = {
  ...COMMON_IMPORT_ISSUE_MESSAGES,
  PARENT_CYCLE: "Induk membentuk lingkaran. Periksa jalur induk.",
};
