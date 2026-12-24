package csvimport

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type part struct {
	name     string
	filename string // empty for a text field
	body     string
}

func multipartRequest(t *testing.T, parts ...part) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, p := range parts {
		var err error
		var pw interface{ Write([]byte) (int, error) }
		if p.filename != "" {
			pw, err = w.CreateFormFile(p.name, p.filename)
		} else {
			pw, err = w.CreateFormField(p.name)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pw.Write([]byte(p.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/import/preview", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

const goodCSV = "CODE,NAME\r\nA,Alpha\r\n"

func TestReadUploadHappyPath(t *testing.T) {
	req := multipartRequest(t, part{"file", "x.csv", goodCSV})
	tbl, fields, err := ReadUpload(req, testSpec, testLimits, UploadOptions{})
	if err != nil {
		t.Fatalf("ReadUpload: %v", err)
	}
	if len(tbl.Rows) != 1 || tbl.Rows[0].Cells[1] != "Alpha" {
		t.Fatalf("rows = %+v", tbl.Rows)
	}
	if len(fields) != 0 {
		t.Fatalf("fields = %v", fields)
	}
}

// AC3
func TestReadUploadFileOneByteOverLimit(t *testing.T) {
	req := multipartRequest(t, part{"file", "x.csv", goodCSV})
	lim := Limits{MaxBytes: int64(len(goodCSV)) - 1, MaxRows: 10}
	_, _, err := ReadUpload(req, testSpec, lim, UploadOptions{})
	mustFileError(t, err, 413, CodeFileTooLarge)

	req = multipartRequest(t, part{"file", "x.csv", goodCSV})
	lim = Limits{MaxBytes: int64(len(goodCSV)), MaxRows: 10}
	if _, _, err := ReadUpload(req, testSpec, lim, UploadOptions{}); err != nil {
		t.Fatalf("exact size must pass: %v", err)
	}
}

// s5-F2 (BR2): the size check comes first. A file one byte over the limit with a wrong header is 413, not 400.
func TestReadUploadSizeBeforeHeader(t *testing.T) {
	bad := "WRONG,HEADER\r\nA,B\r\n"
	req := multipartRequest(t, part{"file", "x.csv", bad})
	_, _, err := ReadUpload(req, testSpec, Limits{MaxBytes: int64(len(bad)) - 1, MaxRows: 10}, UploadOptions{})
	mustFileError(t, err, 413, CodeFileTooLarge)
}

// s4-F2 (BR25, AC27): a module cannot raise the field limit above 2,048 bytes; a lower limit stays.
func TestReadUploadFieldCeiling(t *testing.T) {
	over := multipartRequest(t, part{"reason", "", strings.Repeat("a", 2049)}, part{"file", "x.csv", goodCSV})
	_, _, err := ReadUpload(over, testSpec, testLimits, UploadOptions{Fields: []string{"reason"}, MaxFieldBytes: 4096})
	mustFileError(t, err, 400, CodeFileInvalid)

	atCeiling := multipartRequest(t, part{"reason", "", strings.Repeat("a", 2048)}, part{"file", "x.csv", goodCSV})
	if _, _, err := ReadUpload(atCeiling, testSpec, testLimits, UploadOptions{Fields: []string{"reason"}, MaxFieldBytes: 4096}); err != nil {
		t.Fatalf("2048 bytes must pass: %v", err)
	}

	small := multipartRequest(t, part{"reason", "", "12345678901"}, part{"file", "x.csv", goodCSV})
	_, _, err = ReadUpload(small, testSpec, testLimits, UploadOptions{Fields: []string{"reason"}, MaxFieldBytes: 10})
	mustFileError(t, err, 400, CodeFileInvalid)
}

// s4-F1 (BR25): a body that ends right after the boundary of a part has no final boundary. The upload is not complete,
// even when the file part is whole, because a field after it would be lost.
func TestReadUploadTruncatedBoundary(t *testing.T) {
	const boundary = "XBOUNDARYX"
	body := "--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"x.csv\"\r\n\r\n" +
		goodCSV + "\r\n--" + boundary
	req := httptest.NewRequest(http.MethodPost, "/import/preview", strings.NewReader(body))
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{Fields: []string{"reason"}})
	mustFileError(t, err, 400, CodeFileInvalid)
}

// AC27
func TestReadUploadFields(t *testing.T) {
	opt := UploadOptions{Fields: []string{"reason"}}

	t.Run("allowed field returns trimmed", func(t *testing.T) {
		req := multipartRequest(t, part{"reason", "", "  holiday list  "}, part{"file", "x.csv", goodCSV})
		_, fields, err := ReadUpload(req, testSpec, testLimits, opt)
		if err != nil {
			t.Fatalf("ReadUpload: %v", err)
		}
		if fields["reason"] != "holiday list" {
			t.Fatalf("fields = %v", fields)
		}
	})
	t.Run("field after the file", func(t *testing.T) {
		req := multipartRequest(t, part{"file", "x.csv", goodCSV}, part{"reason", "", "later"})
		_, fields, err := ReadUpload(req, testSpec, testLimits, opt)
		if err != nil || fields["reason"] != "later" {
			t.Fatalf("fields = %v, err = %v", fields, err)
		}
	})
	t.Run("absent allowed field is not in the map", func(t *testing.T) {
		req := multipartRequest(t, part{"file", "x.csv", goodCSV})
		_, fields, err := ReadUpload(req, testSpec, testLimits, opt)
		if err != nil {
			t.Fatalf("ReadUpload: %v", err)
		}
		if _, ok := fields["reason"]; ok {
			t.Fatalf("fields = %v", fields)
		}
	})
	t.Run("undeclared field", func(t *testing.T) {
		req := multipartRequest(t, part{"other", "", "x"}, part{"file", "x.csv", goodCSV})
		_, _, err := ReadUpload(req, testSpec, testLimits, opt)
		mustFileError(t, err, 400, CodeFileInvalid)
	})
	t.Run("no field is declared by default", func(t *testing.T) {
		req := multipartRequest(t, part{"reason", "", "x"}, part{"file", "x.csv", goodCSV})
		_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{})
		mustFileError(t, err, 400, CodeFileInvalid)
	})
	t.Run("repeated field", func(t *testing.T) {
		req := multipartRequest(t, part{"reason", "", "a"}, part{"reason", "", "b"}, part{"file", "x.csv", goodCSV})
		_, _, err := ReadUpload(req, testSpec, testLimits, opt)
		mustFileError(t, err, 400, CodeFileInvalid)
	})
	t.Run("value too long", func(t *testing.T) {
		req := multipartRequest(t, part{"reason", "", strings.Repeat("a", 2049)}, part{"file", "x.csv", goodCSV})
		_, _, err := ReadUpload(req, testSpec, testLimits, opt)
		mustFileError(t, err, 400, CodeFileInvalid)
	})
	t.Run("value at the limit", func(t *testing.T) {
		req := multipartRequest(t, part{"reason", "", strings.Repeat("a", 2048)}, part{"file", "x.csv", goodCSV})
		if _, _, err := ReadUpload(req, testSpec, testLimits, opt); err != nil {
			t.Fatalf("2048 bytes must pass: %v", err)
		}
	})
	t.Run("custom max field bytes", func(t *testing.T) {
		req := multipartRequest(t, part{"reason", "", "abcdef"}, part{"file", "x.csv", goodCSV})
		_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{Fields: []string{"reason"}, MaxFieldBytes: 5})
		mustFileError(t, err, 400, CodeFileInvalid)
	})
}

func TestReadUploadFileCount(t *testing.T) {
	t.Run("no file", func(t *testing.T) {
		req := multipartRequest(t, part{"reason", "", "x"})
		_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{Fields: []string{"reason"}})
		mustFileError(t, err, 400, CodeFileInvalid)
	})
	t.Run("two files", func(t *testing.T) {
		req := multipartRequest(t, part{"file", "a.csv", goodCSV}, part{"file", "b.csv", goodCSV})
		_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{})
		mustFileError(t, err, 400, CodeFileInvalid)
	})
	t.Run("file sent under another name", func(t *testing.T) {
		req := multipartRequest(t, part{"upload", "a.csv", goodCSV})
		_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{})
		mustFileError(t, err, 400, CodeFileInvalid)
	})
	t.Run("file field without a filename", func(t *testing.T) {
		req := multipartRequest(t, part{"file", "", goodCSV})
		_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{})
		mustFileError(t, err, 400, CodeFileInvalid)
	})
}

func TestReadUploadNotMultipart(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/import/preview", strings.NewReader(goodCSV))
	req.Header.Set("Content-Type", "text/csv")
	_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{})
	mustFileError(t, err, 400, CodeFileInvalid)
}

func TestReadUploadPassesReaderErrors(t *testing.T) {
	req := multipartRequest(t, part{"file", "x.csv", "CODE,NAME\r\nA,\xff\r\n"})
	_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{})
	mustFileError(t, err, 400, CodeFileInvalid)

	req = multipartRequest(t, part{"file", "x.csv", "CODE,NOTE\r\nA,B\r\n"})
	_, _, err = ReadUpload(req, testSpec, testLimits, UploadOptions{})
	mustFileError(t, err, 400, CodeHeaderInvalid)
}

func TestReadUploadInvalidLimitsIsNotAFileError(t *testing.T) {
	req := multipartRequest(t, part{"file", "x.csv", goodCSV})
	_, _, err := ReadUpload(req, testSpec, Limits{}, UploadOptions{})
	var fe *FileError
	if err == nil || errors.As(err, &fe) {
		t.Fatalf("want a plain error, got %v", err)
	}
}

func TestReadUploadBodyOverMaxBytesReader(t *testing.T) {
	req := multipartRequest(t, part{"file", "x.csv", goodCSV})
	rec := httptest.NewRecorder()
	req.Body = http.MaxBytesReader(rec, req.Body, 40)
	_, _, err := ReadUpload(req, testSpec, testLimits, UploadOptions{})
	mustFileError(t, err, 413, CodeFileTooLarge)
}
