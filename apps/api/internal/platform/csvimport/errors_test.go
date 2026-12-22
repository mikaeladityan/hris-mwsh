package csvimport

import (
	"strings"
	"testing"
)

// AC29
func TestFileErrorIssue(t *testing.T) {
	_, err := Read(strings.NewReader("CODE,NOTE\nA,B\n"), testSpec, testLimits)
	fe := mustFileError(t, err, 400, CodeHeaderInvalid)
	got := fe.Issue()
	if got.Row != 1 || got.Code != CodeHeaderInvalid || got.Severity != SeverityError {
		t.Fatalf("Issue() = %+v", got)
	}
	if ae := fe.AppError(); ae.Status != 400 {
		t.Fatalf("AppError stays 400, got %d", ae.Status)
	}
}

func TestFileErrorAppError(t *testing.T) {
	cases := []struct {
		fe     *FileError
		status int
		code   string
	}{
		{fileInvalid("not a text file", 0), 400, CodeFileInvalid},
		{&FileError{Status: 400, Code: CodeHeaderInvalid, Detail: "missing NAME", Line: 1}, 400, CodeHeaderInvalid},
		{tooLarge("file over the size limit", 0), 413, CodeFileTooLarge},
		{&FileError{Status: 413, Code: CodeRowLimit, Detail: "too many rows", Line: 102}, 413, CodeRowLimit},
	}
	for _, tc := range cases {
		ae := tc.fe.AppError()
		if ae.Status != tc.status || ae.Code != tc.code {
			t.Errorf("%s: got %d %s", tc.code, ae.Status, ae.Code)
		}
		if strings.TrimSpace(ae.Message) == "" {
			t.Errorf("%s: empty message", tc.code)
		}
	}
}

func TestFileErrorDetailsCarryHeaderAndLine(t *testing.T) {
	ae := (&FileError{Status: 400, Code: CodeHeaderInvalid, Detail: "missing NAME", Line: 1}).AppError()
	d, ok := ae.Details.(map[string]any)
	if !ok || d["detail"] != "missing NAME" || d["line"] != 1 {
		t.Fatalf("details = %#v", ae.Details)
	}
	if (&FileError{Status: 400, Code: CodeFileInvalid}).AppError().Details != nil {
		t.Fatal("no detail and no line: details must be nil")
	}
}

func TestFileErrorMessageNeverHoldsCellText(t *testing.T) {
	_, err := Read(strings.NewReader("CODE,NAME\nsecret-value\n"), testSpec, testLimits)
	fe := mustFileError(t, err, 400, CodeFileInvalid)
	ae := fe.AppError()
	if strings.Contains(ae.Message, "secret-value") || strings.Contains(fe.Detail, "secret-value") {
		t.Fatal("cell text leaked")
	}
}
