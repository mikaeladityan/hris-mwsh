// Package redis builds the go-redis client. Redis serves the rate limit, the act-as session keys,
// and the BFF session. It does not run jobs (ADR 0034 §5).
package redis

import (
	"context"
	"fmt"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Options are the connection settings.
type Options struct {
	Host     string
	Port     int
	Password string
	DB       int
}

// New opens a client and checks that the server answers.
func New(ctx context.Context, o Options) (*goredis.Client, error) {
	client := goredis.NewClient(&goredis.Options{
		Addr:         o.Host + ":" + strconv.Itoa(o.Port),
		Password:     o.Password,
		DB:           o.DB,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
		MaxRetries:   -1, // fail fast at start; callers decide about retries
	})
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("redis: ping %s:%d: %w", o.Host, o.Port, err)
	}
	return client, nil
}
