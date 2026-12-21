package redis_test

import (
	"context"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	platformredis "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/redis"
)

func TestNewPingsAndSelectsTheDatabase(t *testing.T) {
	ctx := context.Background()
	rdb := dbtest.Redis(t, 0)

	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb.Set(ctx, "probe", "a", 0).Err(); err != nil {
		t.Fatal(err)
	}
	other := dbtest.Redis(t, 1)
	if n, _ := other.Exists(ctx, "probe").Result(); n != 0 {
		t.Fatal("slot 1 sees a key of slot 0: the Redis index is shared")
	}
}

func TestNewFailsFastOnUnreachableServer(t *testing.T) {
	_, err := platformredis.New(context.Background(), platformredis.Options{Host: "127.0.0.1", Port: 1})
	if err == nil {
		t.Fatal("want an error for an unreachable server")
	}
}

func TestSlotFlushedAtStart(t *testing.T) {
	ctx := context.Background()
	first := dbtest.Redis(t, 2)
	if err := first.Set(ctx, "stale", "1", 0).Err(); err != nil {
		t.Fatal(err)
	}
	second := dbtest.Redis(t, 2)
	if n, _ := second.Exists(ctx, "stale").Result(); n != 0 {
		t.Fatal("dbtest.Redis did not flush the slot")
	}
}
