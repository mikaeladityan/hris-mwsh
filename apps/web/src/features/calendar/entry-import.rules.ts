// The rules and URLs of the calendar CSV import file routes (calendar/api.md endpoints 19 and 22 to 26, ui.md → Import wizard).
// The routes `app/api/files/calendar-import*.ts` pass these rules to the platform handlers `handleCsvUpload` and
// `handleCsvDownload`. The browser reads only the URLs. Type imports only: nothing of the server side reaches the client.
import type { CsvDownloadRule, CsvUploadRule } from "@/lib/import-file-route.server";

const KIB = 1024;

/** The largest value of the Settings range `calendar.import.max_file_kib` (16 to 2,048). The API checks the live value (BR45). */
const MAX_ENTRY_FILE_BYTES = 2048 * KIB;
/** Room for the multipart envelope and the `reason` field on top of the file. */
const ENVELOPE_BYTES = 64 * KIB;

export const ENTRY_IMPORT_UPLOAD_PATH = "/api/files/calendar-import";
export const ENTRY_IMPORT_TEMPLATE_PATH = "/api/files/calendar-import-template";
export const ENTRY_IMPORT_TEMPLATE_FILENAME = "template-hari-kalender.csv";
export const SOURCE_IMPORT_TEMPLATE_PATH = "/api/files/calendar-source-template";

/** Upload of the entry CSV: the file and the text field `reason` (BR46). No other field reaches the API. */
export const ENTRY_IMPORT_UPLOAD_RULE: CsvUploadRule = {
  apiPath: "/api/app/calendar/import/entries/preview",
  bodyLimitBytes: MAX_ENTRY_FILE_BYTES + ENVELOPE_BYTES,
  maxFileBytes: MAX_ENTRY_FILE_BYTES,
  fields: ["reason"],
};

export const ENTRY_IMPORT_DOWNLOAD_RULE: CsvDownloadRule = {
  apiPath: "/api/app/calendar/import/entries/template",
};

export const SOURCE_IMPORT_DOWNLOAD_RULE: CsvDownloadRule = {
  apiPath: "/api/app/calendar/import/source/template",
};

/** BR30: the source file is at most 64 KiB, fixed, not a Settings value. */
const SOURCE_FILE_BYTES = 64 * KIB;

export const SOURCE_IMPORT_UPLOAD_PATH = "/api/files/calendar-source-import";
export const SOURCE_IMPORT_TEMPLATE_FILENAME = "template-sumber-hari-libur.csv";

/** Upload of the source CSV: the file only, no text field (calendar/ui.md → Page `/calendar/source/import`). */
export const SOURCE_IMPORT_UPLOAD_RULE: CsvUploadRule = {
  apiPath: "/api/app/calendar/import/source/preview",
  bodyLimitBytes: SOURCE_FILE_BYTES + ENVELOPE_BYTES,
  maxFileBytes: SOURCE_FILE_BYTES,
};
