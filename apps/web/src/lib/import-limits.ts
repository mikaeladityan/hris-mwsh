// Size limits of a CSV import upload, shared by the BFF file routes and the upload panel of every import (platform BR2, S06).
// The file limit is the platform ceiling (`csvimport.CeilingBytes`). The API checks the real limit and answers 413.
const MIB = 1024 * 1024;
const KIB = 1024;

/** The most bytes of the CSV file. */
export const CSV_IMPORT_MAX_FILE_BYTES = 10 * MIB;
/**
 * The row limit that the upload panel shows. The real limit is the Settings parameter `master_data.import.max_rows` (seed 1,000),
 * which the master data admin cannot read. The API answers 413 `IMPORT_ROW_LIMIT` over the real limit.
 */
export const CSV_IMPORT_DEFAULT_MAX_ROWS = 1000;
/** The most bytes of the whole multipart request: the file plus the envelope. */
export const CSV_IMPORT_BODY_LIMIT_BYTES = CSV_IMPORT_MAX_FILE_BYTES + 64 * KIB;
