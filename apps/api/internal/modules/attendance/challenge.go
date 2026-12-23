package attendance

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// challengeKeyPrefix starts every challenge key in Redis. A key is prefix + account id + ":" + the value, so a challenge
// is bound to its account: another account builds another key and never finds it (BR36, AC47).
const challengeKeyPrefix = "attendance:challenge:"

func challengeKey(accountID, token string) string {
	return challengeKeyPrefix + accountID + ":" + token
}

// issueChallenge makes a random one-time value with a life of challengeLife (BR36). An account may hold several, so two
// parallel punches each have one. The rate limit of the route bounds how many an account asks.
func (s *service) issueChallenge(ctx context.Context, user auth.User) (contract.ResponseAttendanceChallenge, error) {
	if _, err := s.employeeOf(ctx, user); err != nil {
		return contract.ResponseAttendanceChallenge{}, err
	}
	raw := make([]byte, challengeRandomBytes)
	if _, err := rand.Read(raw); err != nil {
		return contract.ResponseAttendanceChallenge{}, fmt.Errorf("attendance: random challenge: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	// The value is the issue time: the check uses the service clock, the Redis life is the backstop.
	if err := s.redis.Set(ctx, challengeKey(user.ID, token), strconv.FormatInt(now.UnixMilli(), 10), challengeLife).Err(); err != nil {
		return contract.ResponseAttendanceChallenge{}, fmt.Errorf("attendance: store the challenge: %w", err)
	}
	return contract.ResponseAttendanceChallenge{Challenge: token, ExpiresAt: contract.AttendanceInstant(now.Add(challengeLife))}, nil
}

// challengeIssuedAt reads the issue time of a challenge. found is false for a missing, used, expired, or foreign challenge.
func (s *service) challengeIssuedAt(ctx context.Context, accountID, token string, now time.Time) (issued time.Time, found bool, err error) {
	raw, err := s.redis.Get(ctx, challengeKey(accountID, token)).Result()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return time.Time{}, false, nil
		}
		return time.Time{}, false, fmt.Errorf("attendance: read the challenge: %w", err)
	}
	ms, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, false, nil
	}
	issued = time.UnixMilli(ms)
	if now.Sub(issued) > challengeLife {
		return time.Time{}, false, nil
	}
	return issued, true, nil
}

// consumeChallenge deletes the challenge. It reports true only for the one request that removed it (L364, AC47): two
// parallel requests with one challenge give one winner. A challenge that no longer exists reports false.
func (s *service) consumeChallenge(ctx context.Context, accountID, token string) (bool, error) {
	n, err := s.redis.Del(ctx, challengeKey(accountID, token)).Result()
	if err != nil {
		return false, fmt.Errorf("attendance: delete the challenge: %w", err)
	}
	return n == 1, nil
}
