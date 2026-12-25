package csvimport

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
)

// DefaultMaxFieldBytes is the longest value of a text field that travels with the file (BR25).
const DefaultMaxFieldBytes = 2048

// UploadOptions names the text fields that may travel with the file (BR25).
type UploadOptions struct {
	// Fields are the allowed text field names, for example "reason". None by default.
	Fields []string
	// MaxFieldBytes is the longest value of a field. 0 takes DefaultMaxFieldBytes.
	MaxFieldBytes int
}

// ReadUpload reads the multipart field `file` (exactly one) with Read. It also returns the
// trimmed values of the text fields that opt declares. A field that opt does not declare, a
// repeated field, a value over MaxFieldBytes, a missing file, or a second file gives 400
// IMPORT_FILE_INVALID. A MaxFieldBytes above DefaultMaxFieldBytes counts as DefaultMaxFieldBytes. A body that ends
// before the final boundary gives 400 too. A file over MaxBytes gives 413 IMPORT_FILE_TOO_LARGE.
//
// It streams the body, so the file never lands in a temporary file. The route chain adds
// middleware.BodyLimit before it (S06, S19).
func ReadUpload(r *http.Request, spec Spec, lim Limits, opt UploadOptions) (*Table, map[string]string, error) {
	if err := lim.Check(); err != nil {
		return nil, nil, err
	}
	maxField := opt.MaxFieldBytes
	// A module may lower the limit; none may raise it above the platform value (BR25, AC27).
	if maxField <= 0 || maxField > DefaultMaxFieldBytes {
		maxField = DefaultMaxFieldBytes
	}
	allowed := make(map[string]bool, len(opt.Fields))
	for _, f := range opt.Fields {
		allowed[f] = true
	}

	mr, err := r.MultipartReader()
	if err != nil {
		return nil, nil, uploadError(err, "not a multipart request")
	}

	var table *Table
	fields := map[string]string{}
	for {
		part, err := mr.NextPart()
		// Only a bare io.EOF is the final boundary. multipart wraps io.EOF in another error when the body ends
		// before the final boundary: that upload is cut off.
		if err == io.EOF { //nolint:errorlint // a wrapped EOF is a cut-off body, not the end
			break
		}
		if err != nil {
			return nil, nil, uploadError(err, "cannot read the multipart body")
		}
		name := part.FormName()

		if name == "file" {
			if table != nil || part.FileName() == "" {
				return nil, nil, fileInvalid("exactly one file is required", 0)
			}
			table, err = Read(part, spec, lim)
			if err != nil {
				return nil, nil, uploadError(err, "cannot read the file")
			}
			continue
		}

		if !allowed[name] || part.FileName() != "" {
			return nil, nil, fileInvalid("unexpected field", 0)
		}
		if _, dup := fields[name]; dup {
			return nil, nil, fileInvalid("repeated field", 0)
		}
		value, err := readField(part, maxField)
		if err != nil {
			return nil, nil, uploadError(err, "cannot read a field")
		}
		fields[name] = value
	}

	if table == nil {
		return nil, nil, fileInvalid("exactly one file is required", 0)
	}
	return table, fields, nil
}

func readField(part *multipart.Part, max int) (string, error) {
	b, err := io.ReadAll(io.LimitReader(part, int64(max)+1))
	if err != nil {
		return "", err
	}
	if len(b) > max {
		return "", fileInvalid("field over the size limit", 0)
	}
	return strings.TrimSpace(string(b)), nil
}

// uploadError keeps a *FileError and maps the body limit error to 413. Any other error of
// the multipart layer or the body (a cut-off upload, a bad boundary) is a bad file. The
// limits check runs before the body is read, so no programmer error reaches this function.
func uploadError(err error, detail string) error {
	var fe *FileError
	if errors.As(err, &fe) {
		return fe
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return tooLarge("request body over the size limit", 0)
	}
	if errors.Is(err, multipart.ErrMessageTooLarge) {
		return tooLarge("request body over the size limit", 0)
	}
	return fileInvalid(detail, 0)
}
