// Size limits of a CSV import upload, shared by the BFF file routes and the upload panel of every import (platform BR2, S06).
// The file limit is the platform ceiling (`csvimport.CeilingBytes`). The API checks the real limit and answers 413.
const MIB = 1024 * 1024;
const KIB = 1024;

/** The most bytes of the CSV file. */
export const CSV_IMPORT_MAX_FILE_BYTES = 10 * MIB;
/** The most bytes of the whole multipart request: the file plus the envelope. */
export const CSV_IMPORT_BODY_LIMIT_BYTES = CSV_IMPORT_MAX_FILE_BYTES + 64 * KIB;
