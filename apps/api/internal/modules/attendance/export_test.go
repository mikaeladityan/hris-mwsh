package attendance

import (
	"context"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
)

// TestService exposes the self-service use cases to the tests of package attendance_test. T13 proves the use cases
// here; T14 proves the same cases again through the routes.
type TestService struct{ s *service }

// NewTestService builds the service as Register does.
func NewTestService(d deps.Deps, services Services) *TestService {
	return &TestService{s: newService(d, services)}
}

// as puts the request user in the context, as the Authenticate middleware does: the activity writer needs it (S02).
func as(ctx context.Context, account string) (context.Context, auth.User) {
	user := auth.User{ID: account, Email: account + "@example.test"}
	return auth.WithUser(ctx, user), user
}

func (t *TestService) StartBreak(ctx context.Context, account, key string) (contract.ResponseAttendanceBreak, bool, error) {
	ctx, user := as(ctx, account)
	return t.s.startBreak(ctx, user, key)
}

func (t *TestService) EndBreak(ctx context.Context, account, key string) (contract.ResponseAttendanceBreak, bool, error) {
	ctx, user := as(ctx, account)
	return t.s.endBreak(ctx, user, key)
}

func (t *TestService) Today(ctx context.Context, account string) (contract.ResponseAttendanceToday, error) {
	ctx, user := as(ctx, account)
	return t.s.today(ctx, user)
}

func (t *TestService) History(ctx context.Context, account, month string) (contract.ResponseAttendanceMyHistory, error) {
	ctx, user := as(ctx, account)
	return t.s.history(ctx, user, month)
}

// RebuildStatus runs the status job once and returns what it did.
func (t *TestService) RebuildStatus(ctx context.Context) (RebuildResult, error) {
	return t.s.rebuildStatus(ctx)
}

// Rejudge runs the rejudge job once and returns what it did.
func (t *TestService) Rejudge(ctx context.Context, args RejudgeArgs) (RebuildResult, error) {
	return t.s.rejudge(ctx, args)
}

// RetainEvidence runs the retention job once.
func (t *TestService) RetainEvidence(ctx context.Context) (RetentionResult, error) {
	return t.s.retainEvidence(ctx)
}

// CleanupAttempts runs the attempts job once and returns the number of deleted rows.
func (t *TestService) CleanupAttempts(ctx context.Context) (int, error) {
	return t.s.cleanupAttempts(ctx)
}

// NotifyRetentionFailure sends the alert of a retention job that failed on its last attempt (BR25).
func (t *TestService) NotifyRetentionFailure(ctx context.Context) error {
	return t.s.notifyRetentionFailure(ctx)
}

func (t *TestService) OwnEvidence(ctx context.Context, account, punchID string) (contract.ResponseAttendanceEvidence, error) {
	ctx, user := as(ctx, account)
	return t.s.ownEvidence(ctx, user, punchID)
}
