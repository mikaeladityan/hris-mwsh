import type { SettingsImportListDTO } from "@/lib/contract-types";

/** The Data Master lists that the import accepts: the `SettingsImportList` enum of the contract (BR41). */
export const IMPORT_LISTS = [
  "companies",
  "locations",
  "location-types",
  "employee-types",
  "work-arrangements",
  "assignment-types",
  "status-change-reasons",
] as const satisfies readonly SettingsImportListDTO[];

export function isImportList(value: string | null | undefined): value is SettingsImportListDTO {
  return (IMPORT_LISTS as readonly string[]).includes(value ?? "");
}

/** The BFF file route of the settings import: POST uploads the file, GET downloads the template. The query `list` names the list. */
export const SETTINGS_IMPORT_FILE_ROUTE = "/api/files/settings-master-data-import";

export const settingsImportFileUrl = (list: SettingsImportListDTO): string =>
  `${SETTINGS_IMPORT_FILE_ROUTE}?list=${list}`;
