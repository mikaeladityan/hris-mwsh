package csvimport

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"

// AppError maps the file error to the platform error body: 400 for a bad file or header,
// 413 for a limit. The message is a fixed text, never cell text (E04). Detail and Line go
// in details, so the web can name the header or the line (BR4, BR5).
func (e *FileError) AppError() *httpx.AppError {
	var ae *httpx.AppError
	switch e.Code {
	case CodeFileTooLarge:
		ae = httpx.PayloadTooLarge("The file is over the size limit.", e.Code)
	case CodeRowLimit:
		ae = httpx.PayloadTooLarge("The file has more rows than the limit.", e.Code)
	case CodeHeaderInvalid:
		ae = httpx.BadRequest("The header row of the file is not valid.", e.Code)
	default:
		ae = httpx.BadRequest("The file is not a valid CSV file.", CodeFileInvalid)
	}
	details := map[string]any{}
	if e.Detail != "" {
		details["detail"] = e.Detail
	}
	if e.Line > 0 {
		details["line"] = e.Line
	}
	if len(details) > 0 {
		ae.Details = details
	}
	return ae
}

// Issue gives a row issue with the line and the code, so a module with its own 422 body
// can map the refused file itself (BR27). The platform AppError stays 400 or 413.
func (e *FileError) Issue() Issue {
	return Issue{Row: e.Line, Code: e.Code, Severity: SeverityError}
}
