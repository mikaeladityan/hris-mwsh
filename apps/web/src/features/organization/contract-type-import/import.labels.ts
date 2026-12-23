import { COMMON_IMPORT_ISSUE_MESSAGES } from "@/components/import/import-error-messages";

/** The required columns of the header row, in file order (`api.md` → Import of contract types). */
export const CONTRACT_TYPE_IMPORT_HEADERS = ["name", "category"] as const;

/** Column name to the label of the sample and issue tables (`ui.md` → Import). */
export const CONTRACT_TYPE_COLUMN_LABELS: Readonly<Record<string, string>> = {
  name: "Nama",
  category: "Kategori",
  default_months: "Bulan Standar",
};

/**
 * The text of an issue code. `CONTRACT_TYPE_IN_USE` is the code of the manual 409 (a category change of a used type,
 * BR29, AC47); the text is the manual text. A code that is not listed shows the platform fallback text (DS-W09).
 */
export const CONTRACT_TYPE_ISSUE_MESSAGES: Readonly<Record<string, string>> = {
  ...COMMON_IMPORT_ISSUE_MESSAGES,
  CONTRACT_TYPE_IN_USE: "Kategori tidak dapat diubah karena jenis ini dipakai kontrak.",
};
