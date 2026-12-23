// The rules and URLs of the assignment CSV import file routes (schedule/api.md → CSV import, BR41, BR45).
// The routes `app/api/files/schedule-assignment-import*.ts` pass these rules to the platform handlers `handleCsvUpload` and
// `handleCsvDownload`. The browser reads only the URLs. Type imports only: nothing of the server side reaches the client.
import type { CsvDownloadRule, CsvUploadRule } from "@/lib/import-file-route.server";

const KIB = 1024;
const MIB = 1024 * KIB;

/**
 * The outer guard of the BFF. The live limit is the Settings value `schedule.import.max_file_bytes` (first value 1 MiB, BR45);
 * the API checks it at the call and answers 413. The guard only stops a body far above any sane Settings value.
 */
const MAX_ASSIGNMENT_FILE_BYTES = 8 * MIB;
/** Room for the multipart envelope on top of the file. */
const ENVELOPE_BYTES = 64 * KIB;

export const ASSIGNMENT_IMPORT_UPLOAD_PATH = "/api/files/schedule-assignment-import";
export const ASSIGNMENT_IMPORT_TEMPLATE_PATH = "/api/files/schedule-assignment-import-template";
export const ASSIGNMENT_IMPORT_TEMPLATE_FILENAME = "template-penetapan-pola-kerja.csv";

/** Upload of the assignment CSV: the file only, no text field (the preview body has no other part). */
export const ASSIGNMENT_IMPORT_UPLOAD_RULE: CsvUploadRule = {
  apiPath: "/api/app/schedule/assignments/import/preview",
  bodyLimitBytes: MAX_ASSIGNMENT_FILE_BYTES + ENVELOPE_BYTES,
  maxFileBytes: MAX_ASSIGNMENT_FILE_BYTES,
};

export const ASSIGNMENT_IMPORT_DOWNLOAD_RULE: CsvDownloadRule = {
  apiPath: "/api/app/schedule/assignments/import/template",
};
