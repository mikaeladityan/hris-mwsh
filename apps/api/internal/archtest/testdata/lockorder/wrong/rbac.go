package wrong

import "context"

const (
	lockDivisionTree  int64 = 7_301_001
	lockPositionOrder int64 = 7_301_002
	lockRbacGrant     int64 = 7_301_003
)

func takeLock(_ context.Context, _ any, _ int64) error { return nil }

// A function that takes RBAC_GRANT before DIVISION_TREE. This is the positive control of the rule.
func GrantBeforeTree(ctx context.Context, q any) error {
	if err := takeLock(ctx, q, lockRbacGrant); err != nil {
		return err
	}
	return takeLock(ctx, q, lockDivisionTree)
}

// A function literal is a scope of its own: the wrong order inside it is a violation.
func InsideLiteral(ctx context.Context, q any) error {
	run := func() error {
		if err := takeLock(ctx, q, lockRbacGrant); err != nil {
			return err
		}
		return takeLock(ctx, q, lockPositionOrder)
	}
	return run()
}
