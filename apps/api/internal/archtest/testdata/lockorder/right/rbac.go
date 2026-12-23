package right

import "context"

const (
	lockDivisionTree  int64 = 7_301_001
	lockPositionOrder int64 = 7_301_002
	lockRbacGrant     int64 = 7_301_003
)

func takeLock(_ context.Context, _ any, _ int64) error { return nil }

func TreeThenOrderThenGrant(ctx context.Context, q any) error {
	for _, key := range []int64{lockDivisionTree, lockPositionOrder, lockRbacGrant} {
		_ = key
	}
	if err := takeLock(ctx, q, lockDivisionTree); err != nil {
		return err
	}
	if err := takeLock(ctx, q, lockPositionOrder); err != nil {
		return err
	}
	return takeLock(ctx, q, lockRbacGrant)
}

// Two functions that each take one lock do not constrain each other.
func GrantOnly(ctx context.Context, q any) error { return takeLock(ctx, q, lockRbacGrant) }

func TreeOnly(ctx context.Context, q any) error { return takeLock(ctx, q, lockDivisionTree) }
