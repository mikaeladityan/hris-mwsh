package csvimport

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

// WriteTemplate writes the template of an import: a UTF-8 BOM, the header row, then each
// note row, with CRLF line ends (BR9). The first cell of every note row must start with `#`,
// so an unedited template never imports its example (BR5). Nothing is written when the input
// is wrong.
func WriteTemplate(w io.Writer, headers []string, noteRows [][]string) error {
	if len(headers) == 0 {
		return errors.New("csvimport: template needs at least one header")
	}
	for i, row := range noteRows {
		if len(row) == 0 || !strings.HasPrefix(row[0], "#") {
			return fmt.Errorf("csvimport: note row %d must start with #", i+1)
		}
	}

	var buf bytes.Buffer
	buf.WriteString("\uFEFF")
	cw := csv.NewWriter(&buf)
	cw.UseCRLF = true
	if err := cw.Write(headers); err != nil {
		return err
	}
	for _, row := range noteRows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// ServeTemplate sends the template as a CSV download. It checks the input before it sets any
// header, so a wrong input writes nothing.
func ServeTemplate(w http.ResponseWriter, filename string, headers []string, noteRows [][]string) error {
	name := strings.TrimSpace(filename)
	if name == "" || strings.ContainsAny(name, "\r\n\x00") {
		return errors.New("csvimport: template filename is not valid")
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	if disposition == "" {
		return errors.New("csvimport: template filename is not valid")
	}

	var buf bytes.Buffer
	if err := WriteTemplate(&buf, headers, noteRows); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", disposition)
	h.Set("Cache-Control", "no-store")
	_, err := w.Write(buf.Bytes())
	return err
}
