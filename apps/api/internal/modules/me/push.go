package me

import (
	"context"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
)

// The limits of a push subscription (BR37, BR39; data.md). The table has the same CHECKs.
const (
	maxPushEndpointLength = 2048
	// maxPushDevices is the cap of subscriptions for one account (BR39). User decision 2026-12-22: 3. It is
	// a code constant, not a Settings parameter.
	maxPushDevices   = 3
	p256dhLength     = 87 // base64url of the 65-byte uncompressed P-256 point
	authSecretLength = 22 // base64url of 16 bytes
	authSecretBytes  = 16
)

// The activity texts of the subscription routes (api.md → Activity rows). They hold no endpoint and no key (BR48).
const (
	pushOnText  = "Mengaktifkan notifikasi perangkat"
	pushOffText = "Mematikan notifikasi perangkat"
)

// pushValidation is the 422 for a request that the spec cannot check alone.
func pushValidation(field, message string) error {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: "custom", Path: []any{field}, Message: message}})
}

// pushRefusal is a 422 with its own machine code (PUSH_DEVICE_LIMIT, PUSH_KEY_MISMATCH).
func pushRefusal(code, message string) error {
	return &httpx.AppError{Status: 422, Class: "ValidationError", Code: code, Message: message}
}

// registerPush stores the subscription of one browser for the token account (BR36, BR38). It checks the
// endpoint and the keys (BR37), the application server key (BR42), and the device cap (BR39), all before
// a row is written. The cap check and the write run under the advisory lock of the account (D14, T07).
// vapidPublicKey is the configured public key, base64url; empty means push is off and nothing matches.
// The activity row is written once for a new owner of an endpoint; a repeat by the owner only replaces the keys.
func (s *service) registerPush(ctx context.Context, accountID string, req contract.RequestPushSubscription, vapidPublicKey string) (contract.ResponsePushSubscription, error) {
	if err := validatePushRequest(req); err != nil {
		return contract.ResponsePushSubscription{}, err
	}
	keyID, err := matchVAPIDKey(req.ApplicationServerKey, vapidPublicKey)
	if err != nil {
		return contract.ResponsePushSubscription{}, err
	}
	hash := hashEndpoint(req.Endpoint)

	var out contract.ResponsePushSubscription
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockPushDevices(ctx, accountID); err != nil {
			return fmt.Errorf("push: lock devices: %w", err)
		}
		others, err := q.CountPushSubscriptionsExcept(ctx, store.CountPushSubscriptionsExceptParams{AccountID: accountID, EndpointHash: hash})
		if err != nil {
			return fmt.Errorf("push: count devices: %w", err)
		}
		if others >= maxPushDevices {
			return pushRefusal("PUSH_DEVICE_LIMIT", fmt.Sprintf("Maksimal %d perangkat untuk notifikasi", maxPushDevices))
		}
		row, err := q.UpsertPushSubscription(ctx, store.UpsertPushSubscriptionParams{
			AccountID: accountID, Endpoint: req.Endpoint, EndpointHash: hash,
			P256dh: req.Keys.P256dh, Auth: req.Keys.Auth, VapidKeyID: keyID,
		})
		if err != nil {
			return fmt.Errorf("push: upsert: %w", err)
		}
		if row.PreviousAccountID != accountID {
			if err := s.activity.LogTx(ctx, tx, activity.Create, pushOnText); err != nil {
				return err
			}
		}
		out = contract.ResponsePushSubscription{EndpointHash: row.EndpointHash, CreatedAt: jsontime.Time(row.CreatedAt.Time)}
		return nil
	})
	return out, err
}

// pushStatus answers whether this browser is registered for the token account (S05). Another
// account's hash and an unknown hash are both a 404. The answer holds no endpoint and no key (BR48).
func (s *service) pushStatus(ctx context.Context, accountID, endpointHash string) (contract.ResponsePushSubscription, error) {
	row, err := s.q().GetPushSubscriptionByHash(ctx, store.GetPushSubscriptionByHashParams{EndpointHash: endpointHash, AccountID: accountID})
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponsePushSubscription{}, notFound("Perangkat tidak terdaftar untuk notifikasi")
	}
	if err != nil {
		return contract.ResponsePushSubscription{}, fmt.Errorf("push: status: %w", err)
	}
	return contract.ResponsePushSubscription{EndpointHash: row.EndpointHash, CreatedAt: jsontime.Time(row.CreatedAt.Time)}, nil
}

// deletePush removes the own subscription of this browser (BR45). The row and the activity row go in one
// transaction. Another account's hash, an unknown hash, and a second delete are all a 404.
func (s *service) deletePush(ctx context.Context, accountID, endpointHash string) (contract.ResponsePushSubscriptionDeleted, error) {
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := store.New(tx).DeletePushSubscriptionByHash(ctx, store.DeletePushSubscriptionByHashParams{EndpointHash: endpointHash, AccountID: accountID})
		if err != nil {
			return fmt.Errorf("push: delete: %w", err)
		}
		if n == 0 {
			return notFound("Perangkat tidak terdaftar untuk notifikasi")
		}
		return s.activity.LogTx(ctx, tx, activity.Delete, pushOffText)
	})
	if err != nil {
		return contract.ResponsePushSubscriptionDeleted{}, err
	}
	return contract.ResponsePushSubscriptionDeleted{EndpointHash: endpointHash}, nil
}

// hashEndpoint is the lower-case hex SHA-256 of the UTF-8 endpoint. The table CHECK ties the column to it.
func hashEndpoint(endpoint string) string {
	sum := sha256.Sum256([]byte(endpoint))
	return hex.EncodeToString(sum[:])
}

// decodeBase64URL reads base64url with or without padding.
func decodeBase64URL(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// matchVAPIDKey checks that the key of the browser is the configured one (BR42) and returns the id that the
// row stores: the lower-case hex SHA-256 of the public key bytes. An empty configured key never matches.
func matchVAPIDKey(applicationServerKey, configured string) (string, error) {
	mismatch := pushRefusal("PUSH_KEY_MISMATCH", "Kunci server notifikasi berubah. Aktifkan ulang notifikasi")
	if configured == "" {
		return "", mismatch
	}
	want, err := decodeBase64URL(configured)
	if err != nil {
		return "", fmt.Errorf("push: the configured VAPID public key is not base64url: %w", err)
	}
	got, err := decodeBase64URL(applicationServerKey)
	if err != nil || string(got) != string(want) {
		return "", mismatch
	}
	sum := sha256.Sum256(want)
	return hex.EncodeToString(sum[:]), nil
}

// validatePushRequest repeats the checks of the spec and adds the ones the spec cannot state: the key
// bytes and the literal IP of the host (BR37). The address behind a name is checked at connect time.
func validatePushRequest(req contract.RequestPushSubscription) error {
	if err := validatePushEndpoint(req.Endpoint); err != nil {
		return err
	}
	if len(req.Keys.P256dh) != p256dhLength {
		return pushValidation("keys.p256dh", "Kunci p256dh harus 87 karakter")
	}
	point, err := decodeBase64URL(req.Keys.P256dh)
	if err != nil {
		return pushValidation("keys.p256dh", "Kunci p256dh harus base64url")
	}
	if _, err := ecdh.P256().NewPublicKey(point); err != nil {
		return pushValidation("keys.p256dh", "Kunci p256dh bukan titik P-256 yang sah")
	}
	if len(req.Keys.Auth) != authSecretLength {
		return pushValidation("keys.auth", "Kunci auth harus 22 karakter")
	}
	secret, err := decodeBase64URL(req.Keys.Auth)
	if err != nil || len(secret) != authSecretBytes {
		return pushValidation("keys.auth", "Kunci auth harus base64url dari 16 byte")
	}
	return nil
}

// validatePushEndpoint refuses a URL that is not https, is too long, holds credentials, has no host,
// names localhost, or has a literal IP host that is not public (BR37).
func validatePushEndpoint(endpoint string) error {
	const field = "endpoint"
	if endpoint == "" || len(endpoint) > maxPushEndpointLength {
		return pushValidation(field, "Endpoint harus 1 sampai 2.048 karakter")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Hostname() == "" {
		return pushValidation(field, "Endpoint harus URL https")
	}
	if u.User != nil {
		return pushValidation(field, "Endpoint tidak boleh memuat kredensial")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return pushValidation(field, "Endpoint harus alamat publik")
	}
	if addr, err := netip.ParseAddr(u.Hostname()); err == nil {
		if push.ControlPublicOnly("tcp", netip.AddrPortFrom(addr, 443).String(), nil) != nil {
			return pushValidation(field, "Endpoint harus alamat publik")
		}
	}
	return nil
}
