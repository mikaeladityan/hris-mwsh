package logging_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/logging"
)

func TestNewWritesJSONAtTheConfiguredLevel(t *testing.T) {
	var buf bytes.Buffer
	logger := logging.New(&buf, "warn")

	logger.Info("hidden")
	logger.Warn("shown", "requestId", "r1")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1 (info is below warn): %q", len(lines), buf.String())
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if rec["msg"] != "shown" || rec["level"] != "WARN" || rec["requestId"] != "r1" {
		t.Fatalf("record = %v", rec)
	}
}

func TestUnknownLevelMeansInfo(t *testing.T) {
	var buf bytes.Buffer
	logging.New(&buf, "nonsense").Info("kept")
	if !strings.Contains(buf.String(), "kept") {
		t.Fatal("info record missing")
	}
}
