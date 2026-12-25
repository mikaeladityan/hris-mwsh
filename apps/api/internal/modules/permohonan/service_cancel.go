package permohonan

// The cancel of an own PENDING request (plan T47; flow.md → Main flow, Lock order; api.md → /me/requests/{id}/cancel).
// One db.InTx holds, in this order:
//
//  1. the command-key lock (7_312_005), before any read of the request;
//  2. the own-row check (404 for another owner, S05);
//  3. GetCommand: a hit replays the stored result and ends here (AC29);
//  4. the header lock of a PENDING request (BR24): any other status is 409, an APPROVED request included (AC24);
//  5. the later steps close as CANCELLED, the claims and the hold are released, the header becomes CANCELLED;
//  6. the activity line and InsertCommand as the last write (S02, S11).
//
// The cancellation of an APPROVED request is another request kind: service_cancel_submit.go and service_cancel_apply.go.
// This file also holds the pure helpers that both halves use.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

const (
	// scopeCancel and scopeCancellation are the "scope" column of permohonan_commands (data.md).
	scopeCancel       = "CANCEL"
	scopeCancellation = "CANCELLATION"
)

// cancelInput is an own cancel after the handler read it. The handler takes the caller from the token and the key from
// the body. A cancel has no other body field (api.md).
type cancelInput struct {
	User           auth.User
	RequestID      string
	IdempotencyKey string
}

// Cancel cancels an own PENDING request. The same key and target return the first result (200). The same key on another
// target is 409 IDEMPOTENCY_CONFLICT (S11).
func (s *service) Cancel(ctx context.Context, in cancelInput) (decidedRequest, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if key == "" || len(key) > maxCreateKeyLength {
		return decidedRequest{}, errValidation("IDEMPOTENCY_KEY", "Kunci permintaan wajib diisi dan paling panjang 64 karakter", "idempotency_key")
	}
	if in.User.ID == "" || in.RequestID == "" {
		return decidedRequest{}, errors.New("permohonan: cancel without a caller or a request")
	}
	in.IdempotencyKey = key

	hash := cancelHash(in.RequestID)
	var out decidedRequest
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		out, err = s.cancelTx(ctx, tx, in, hash)
		return err
	})
	if err != nil {
		return decidedRequest{}, err
	}
	return out, nil
}

func (s *service) cancelTx(ctx context.Context, tx pgx.Tx, in cancelInput, hash string) (decidedRequest, error) {
	q := store.New(tx)
	if err := q.LockCommandKey(ctx, commandKey(in.User.ID, scopeCancel, in.IdempotencyKey)); err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: lock command key: %w", err)
	}
	target, requester, err := readOwnRequest(ctx, q, in.User.ID, in.RequestID)
	if err != nil {
		return decidedRequest{}, err
	}
	if prior, found, err := findCommand(ctx, q, in.User.ID, scopeCancel, in.IdempotencyKey); err != nil || found {
		if err != nil {
			return decidedRequest{}, err
		}
		return replayCommand(prior, in.RequestID, hash)
	}

	header, err := q.LockPendingRequest(ctx, in.RequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		// An APPROVED request is not cancelled by this route: its days leave through a cancellation (AC24).
		return decidedRequest{}, domainError(CodeConflict, "Pengajuan sudah tidak menunggu persetujuan")
	}
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: lock request: %w", err)
	}
	if err := s.cancelEffects(ctx, tx, header); err != nil {
		return decidedRequest{}, err
	}
	if err := s.Activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Membatalkan %s %s untuk %s", kindLabel(target.Kind), target.Reference, requester.FullName)); err != nil {
		return decidedRequest{}, err
	}
	return s.storeCommandResult(ctx, q, in.User.ID, scopeCancel, in.IdempotencyKey, in.RequestID, hash, in.RequestID)
}

// cancelEffects closes the later steps, releases the claims and the hold (BR24), and ends the request as CANCELLED.
// A cancel makes no ledger call for a type that deducts nothing (AC27).
func (s *service) cancelEffects(ctx context.Context, tx dbtx, header store.PermohonanRequest) error {
	q := store.New(tx)
	if _, err := q.CloseWaitingSteps(ctx, store.CloseWaitingStepsParams{RequestID: header.ID, Status: store.PermohonanStepStatusCANCELLED}); err != nil {
		return fmt.Errorf("permohonan: close waiting steps: %w", err)
	}
	if _, err := q.ReleaseDayClaims(ctx, header.ID); err != nil {
		return fmt.Errorf("permohonan: release claims: %w", err)
	}
	if err := s.releaseHold(ctx, tx, header); err != nil {
		return err
	}
	if _, err := q.FinishRequest(ctx, store.FinishRequestParams{ID: header.ID, Status: store.PermohonanStatusCANCELLED}); err != nil {
		return wrapFinish(err)
	}
	return nil
}

// readOwnRequest reads a request and its requester. A request of another owner, and a missing one, give the same 404
// (S05). The caller is the requester account: an act-as or HR creator does not own the request.
func readOwnRequest(ctx context.Context, q *store.Queries, accountID, requestID string) (store.PermohonanRequest, store.GetEmployeeAccountRow, error) {
	notFound := domainError(CodeNotFound, "Pengajuan tidak ditemukan")
	target, err := q.GetRequest(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.PermohonanRequest{}, store.GetEmployeeAccountRow{}, notFound
	}
	if err != nil {
		return store.PermohonanRequest{}, store.GetEmployeeAccountRow{}, fmt.Errorf("permohonan: read request: %w", err)
	}
	requester, err := q.GetEmployeeAccount(ctx, target.EmployeeID)
	if err != nil {
		return store.PermohonanRequest{}, store.GetEmployeeAccountRow{}, fmt.Errorf("permohonan: read requester account: %w", err)
	}
	if !requester.AccountID.Valid || requester.AccountID.String != accountID {
		return store.PermohonanRequest{}, store.GetEmployeeAccountRow{}, notFound
	}
	return target, requester, nil
}

// findCommand reads the stored command of the key. found is false when the key is new.
func findCommand(ctx context.Context, q *store.Queries, accountID, scope, key string) (store.PermohonanCommand, bool, error) {
	prior, err := q.GetCommand(ctx, store.GetCommandParams{AccountID: accountID, Scope: scope, IdempotencyKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.PermohonanCommand{}, false, nil
	}
	if err != nil {
		return store.PermohonanCommand{}, false, fmt.Errorf("permohonan: read command: %w", err)
	}
	return prior, true, nil
}

// replayCommand returns the stored result of a cancel or a cancellation. Another target or another body on the key is
// 409 IDEMPOTENCY_CONFLICT and changes no row (S11).
func replayCommand(prior store.PermohonanCommand, requestID, hash string) (decidedRequest, error) {
	if prior.RequestID != requestID || prior.RequestHash != hash {
		return decidedRequest{}, domainError(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk pembatalan lain")
	}
	var out decidedRequest
	if err := json.Unmarshal(prior.ResponseSnapshot, &out); err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: read stored result: %w", err)
	}
	out.Replayed = true
	return out, nil
}

// storeCommandResult reads the result request, stores it as the command of the target, and returns it. InsertCommand is
// the last write of the transaction, so a replay finds the committed result and nothing else (S11). The command names
// the target; the result is the target for a cancel and the new CANCELLATION header for a cancellation.
func (s *service) storeCommandResult(ctx context.Context, q *store.Queries, accountID, scope, key, targetID, hash, resultID string) (decidedRequest, error) {
	header, err := q.GetRequest(ctx, resultID)
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: read command result: %w", err)
	}
	steps, err := q.ListSteps(ctx, resultID)
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: list steps: %w", err)
	}
	out := decidedRequest{Request: header, Steps: steps}
	snapshot, err := json.Marshal(out)
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: store command snapshot: %w", err)
	}
	if _, err := q.InsertCommand(ctx, store.InsertCommandParams{
		AccountID: accountID, Scope: scope, IdempotencyKey: key, RequestID: targetID, RequestHash: hash, ResponseSnapshot: snapshot,
	}); err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: store command: %w", err)
	}
	return out, nil
}

// cancelHash covers the scope and the target. A cancel has no other body field, so the same key on another target never
// matches (AC29).
func cancelHash(targetID string) string {
	return hashOf([]any{scopeCancel, targetID})
}

// cancellationDay is one claim that a cancellation names: a work date and its half-day part.
type cancellationDay struct {
	Date time.Time
	Part store.PermohonanDayPart
}

// cancellationHash covers the scope, the target, the reason, and the days in date order, so two spellings of one choice
// have one hash and another choice of dates is a reuse of the key (AC29).
func cancellationHash(targetID string, days []cancellationDay, reason string) string {
	sorted := slices.Clone(days)
	slices.SortFunc(sorted, func(a, b cancellationDay) int {
		if c := dateOnly(a.Date).Compare(dateOnly(b.Date)); c != 0 {
			return c
		}
		return strings.Compare(string(a.Part), string(b.Part))
	})
	list := make([]string, 0, len(sorted))
	for _, d := range sorted {
		list = append(list, dateText(d.Date)+"|"+string(d.Part))
	}
	return hashOf([]any{scopeCancellation, targetID, list, reason})
}

func hashOf(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("permohonan: command hash: " + err.Error())
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// claimPart maps the slot of a claim to its day part. "" means a slot that no form creates.
func claimPart(slot pgtype.Range[pgtype.Int4]) store.PermohonanDayPart {
	switch {
	case slot.Lower.Int32 == 0 && slot.Upper.Int32 == 2:
		return store.PermohonanDayPartFULL
	case slot.Lower.Int32 == 0 && slot.Upper.Int32 == 1:
		return store.PermohonanDayPartMORNING
	case slot.Lower.Int32 == 1 && slot.Upper.Int32 == 2:
		return store.PermohonanDayPartAFTERNOON
	default:
		return ""
	}
}

// chooseClaims maps the named days to the claims of the target, in claim id order. A day that is not a claim of the
// target, a repeated day, and an empty choice are 422. A day that is not after today is 422 DAY_PASSED (AC17). A claim that is
// already released is 409 (api.md). Past days are corrected by HR only (BR17).
func chooseClaims(claims []store.PermohonanDayClaim, days []cancellationDay, today time.Time) ([]store.PermohonanDayClaim, error) {
	if len(days) == 0 {
		return nil, errValidation("DAYS", "Pilih paling sedikit satu tanggal", "days")
	}
	chosen := make([]store.PermohonanDayClaim, 0, len(days))
	seen := map[string]bool{}
	for i, d := range days {
		date := dateOnly(d.Date)
		mark := dateText(date) + "|" + string(d.Part)
		if seen[mark] {
			return nil, errValidation("DAYS", "Tanggal tidak boleh dipilih dua kali", "days", i)
		}
		seen[mark] = true
		idx := slices.IndexFunc(claims, func(c store.PermohonanDayClaim) bool {
			return c.WorkDate.Valid && dateOnly(c.WorkDate.Time).Equal(date) && claimPart(c.Slot) == d.Part
		})
		if idx < 0 {
			return nil, errValidation("DAYS", "Tanggal ini bukan bagian dari pengajuan", "days", i)
		}
		if !date.After(dateOnly(today)) {
			return nil, domainError(CodeDayPassed, "Tanggal yang sudah lewat tidak dapat dibatalkan")
		}
		if claims[idx].ReleasedAt.Valid {
			return nil, domainError(CodeConflict, "Tanggal ini sudah dilepas")
		}
		chosen = append(chosen, claims[idx])
	}
	slices.SortFunc(chosen, func(a, b store.PermohonanDayClaim) int { return strings.Compare(a.ID, b.ID) })
	return chosen, nil
}

// ensureClaimsActive is the check of the approval (BR17, AC28): every named claim is still live and after today.
// One claim that fails gives 409 for the whole choice, so nothing is released.
func ensureClaimsActive(claims []store.PermohonanDayClaim, today time.Time) error {
	if len(claims) == 0 {
		return domainError(CodeConflict, "Pembatalan tidak memuat tanggal")
	}
	for _, c := range claims {
		if c.ReleasedAt.Valid || !c.WorkDate.Valid || !dateOnly(c.WorkDate.Time).After(dateOnly(today)) {
			return domainError(CodeConflict, "Ada tanggal yang sudah dilepas atau sudah lewat, pembatalan tidak dapat disetujui")
		}
	}
	return nil
}

// localToday is the business date of the work location of an employee (BR3). The placement that holds the local date
// gives the zone. The local date is one day before, on, or one day after the UTC date, so the three dates are the
// candidates. The latest one that agrees with its own zone wins: a placement that begins on the local date is the one
// in force there (tobp2-r1-r1-s19-F1). With no agreeing date the zone of the UTC date decides.
func (s *service) localToday(ctx context.Context, d dbtx, employeeID string) (time.Time, error) {
	now := s.Now().UTC()
	utcDay := dateOnly(now)
	reads := s.reads(d)
	var utcZoneDate time.Time // the local date by the zone of the UTC date: the fallback, read once (tobp2-r2-r2-s7-F1)
	for _, shift := range []int{1, 0, -1} {
		candidate := utcDay.AddDate(0, 0, shift)
		zone, err := reads.WorkZone(ctx, employeeID, candidate)
		if err != nil {
			return time.Time{}, fmt.Errorf("permohonan: read work zone: %w", err)
		}
		local := localDate(now, zone)
		if local.Equal(candidate) {
			return local, nil
		}
		if shift == 0 {
			utcZoneDate = local
		}
	}
	return utcZoneDate, nil
}
