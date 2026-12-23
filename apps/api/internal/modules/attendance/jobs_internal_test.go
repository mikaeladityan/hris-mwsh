package attendance

import (
	"testing"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// J01 to J03: each kind has its own constant, a retry limit, and a unique rule, so two runs of one kind never overlap and a
// restart inserts one job.
func TestJobArgsHaveAKindAMaxAttemptsAndAUniqueRule(t *testing.T) {
	cases := []struct {
		name     string
		kind     string
		opts     river.InsertOpts
		attempts int
	}{
		{"status rebuild", StatusRebuildArgs{}.Kind(), StatusRebuildArgs{}.InsertOpts(), 3},
		{"evidence retention", EvidenceRetentionArgs{}.Kind(), EvidenceRetentionArgs{}.InsertOpts(), 5},
		{"attempts cleanup", AttemptsCleanupArgs{}.Kind(), AttemptsCleanupArgs{}.InsertOpts(), 3},
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if c.kind == "" || seen[c.kind] {
			t.Errorf("%s: kind %q is empty or used twice", c.name, c.kind)
		}
		seen[c.kind] = true
		if c.opts.MaxAttempts != c.attempts {
			t.Errorf("%s: max attempts = %d, want %d", c.name, c.opts.MaxAttempts, c.attempts)
		}
		if len(c.opts.UniqueOpts.ByState) == 0 && !c.opts.UniqueOpts.ByArgs {
			t.Errorf("%s: no unique rule", c.name)
		}
	}
	rebuild, retention, cleanup := StatusRebuildArgs{}, EvidenceRetentionArgs{}, AttemptsCleanupArgs{}
	if rebuild.Kind() != jobs.KindAttendanceStatusRebuild || retention.Kind() != jobs.KindAttendanceEvidenceRetention ||
		cleanup.Kind() != jobs.KindAttendanceAttemptsCleanup {
		t.Error("a kind does not use the constant of platform/jobs")
	}
}
