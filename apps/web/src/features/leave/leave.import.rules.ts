// The rules and URLs of the adjustment CSV file routes (leave api.md → adjustment-imports, BR16, BR17).
// `app/api/files/leave-adjustment-import*.ts` pass these rules to the platform handlers `handleCsvUpload` and
// `handleCsvDownload`. The browser reads only the URLs. Type imports only: nothing of the server side reaches the client.
import type { CsvDownloadRule, CsvUploadRule } from "@/lib/import-file-route.server";

const KIB = 1024;
const MIB = 1024 * KIB;

/** The file limit of the leave upload (BR17: 5 MiB). The row cap is a Settings value that the API checks (413). */
const MAX_ADJUSTMENT_FILE_BYTES = 5 * MIB;
/** Room for the multipart envelope and the `reason` field on top of the file. */
const ENVELOPE_BYTES = 64 * KIB;

export const LEAVE_IMPORT_UPLOAD_PATH = "/api/files/leave-adjustment-import";
export const LEAVE_IMPORT_TEMPLATE_PATH = "/api/files/leave-adjustment-import-template";
export const LEAVE_IMPORT_TEMPLATE_FILENAME = "template-penyesuaian-saldo-cuti.csv";
export const LEAVE_IMPORT_MAX_FILE_BYTES = MAX_ADJUSTMENT_FILE_BYTES;

/** Upload of the adjustment CSV: the file and the one text field `reason` (the preview body has no other part). */
export const LEAVE_IMPORT_UPLOAD_RULE: CsvUploadRule = {
  apiPath: "/api/app/leave/adjustment-imports/preview",
  bodyLimitBytes: MAX_ADJUSTMENT_FILE_BYTES + ENVELOPE_BYTES,
  maxFileBytes: MAX_ADJUSTMENT_FILE_BYTES,
  fields: ["reason"],
};

export const LEAVE_IMPORT_DOWNLOAD_RULE: CsvDownloadRule = {
  apiPath: "/api/app/leave/adjustment-imports/template",
};
