package dbtest

import (
	"context"
	"time"
)

// NopStorage is an object storage that keeps nothing. A test of the full handler (internal/app, internal/parity) passes
// it, because a module with uploads refuses to start without a storage. It satisfies deps.Storage. A test that checks
// an upload uses its own fake instead.
type NopStorage struct{}

// Put accepts the object and drops it.
func (NopStorage) Put(context.Context, string, []byte, string) error { return nil }

// Delete accepts the call.
func (NopStorage) Delete(context.Context, string) error { return nil }

// PresignGet returns a fixed URL for the key.
func (NopStorage) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://storage.test/" + key, nil
}
