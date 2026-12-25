package overtime

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The order lifecycle after the create (plan T56, docs/modules/overtime/flow.md §3): accept, decline, and cancel. The
// decision of a step is in service_lifecycle_decide.go and reaches the queue through service_lifecycle_source.go.

// CommandInput is what accept, decline, and cancel share. The key is the command key of the call (S11).
type CommandInput struct {
	OrderID         string
	ExpectedVersion int32
	Key             string
}

// DeclineInput adds the optional note of the employee. An empty note stores NULL (amendment A8).
type DeclineInput struct {
	CommandInput
	Note string
}

// CancelInput adds what the handler knows about the caller. HoldsCreateKey is the effective overtime:order:create key of
// the session. ActAs is true when the session acts as another account (BR14, amendment A2).
type CancelInput struct {
	CommandInput
	HoldsCreateKey bool
	ActAs          bool
}

// transition is one command of the lifecycle: who may run it, which status it needs, and its write.
type transition struct {
	operation string
	// authorize answers 404 or 403 from the row before the lock. It never reveals a row of another scope (S05).
	authorize func(order store.OvertimeOrder) error
	// needs is the status rule after the version check. The window start is checked after it.
	needs func(order store.OvertimeOrder) error
	// apply is the conditional UPDATE. Zero rows means that the row moved (D12).
	apply   func(ctx context.Context, q *store.Queries, order store.OvertimeOrder, now time.Time, accountID string) (int64, error)
	logText func(order store.OvertimeOrder) string
	// hashParts are the body parts after the expected version that the request hash binds (S11). A body that changes under
	// the same key is a 409, not a replay.
	hashParts []string
	// closeSteps closes every step that still waits in the same transaction.
	closeSteps bool
}

// AcceptOrder moves an APPROVED order to ACTIVE. Only the employee of the order may accept it (BR4, AB6): any other caller
// gets 404, as for a missing order.
func (s *Service) AcceptOrder(ctx context.Context, actor Actor, in CommandInput) (store.OvertimeOrder, error) {
	return s.runTransition(ctx, actor, in, transition{
		operation: OperationAccept,
		authorize: ownOrder(actor),
		needs:     needsStatus(statusApproved, errConflict(CodeOrderNotApproved, "Perintah lembur belum disetujui atau sudah tidak bisa diterima")),
		apply: func(ctx context.Context, q *store.Queries, o store.OvertimeOrder, now time.Time, account string) (int64, error) {
			return q.AcceptOrder(ctx, store.AcceptOrderParams{ID: o.ID, ExpectedVersion: in.ExpectedVersion, AccountID: account, Now: pgTime(now)})
		},
		logText: func(o store.OvertimeOrder) string { return "Menerima perintah lembur " + o.Reference },
	})
}

// DeclineOrder moves an APPROVED order to DECLINED. The same rules as the accept apply. overtime_orders has no declined_at:
// the DECLINE row of overtime_commands records the time and the account (data.md → gap note 2). The note is written in the
// same transaction as the status. A replay of the key keeps the first note (amendment A8).
func (s *Service) DeclineOrder(ctx context.Context, actor Actor, in DeclineInput) (store.OvertimeOrder, error) {
	note := pgtype.Text{String: in.Note, Valid: in.Note != ""}
	return s.runTransition(ctx, actor, in.CommandInput, transition{
		operation: OperationDecline,
		authorize: ownOrder(actor),
		needs:     needsStatus(statusApproved, errConflict(CodeOrderNotApproved, "Perintah lembur belum disetujui atau sudah tidak bisa ditolak")),
		apply: func(ctx context.Context, q *store.Queries, o store.OvertimeOrder, now time.Time, _ string) (int64, error) {
			return q.DeclineOrder(ctx, store.DeclineOrderParams{ID: o.ID, ExpectedVersion: in.ExpectedVersion, DeclineNote: note, Now: pgTime(now)})
		},
		logText:   func(o store.OvertimeOrder) string { return "Menolak perintah lembur " + o.Reference },
		hashParts: []string{in.Note}, // the note that is stored (tobo-r1-s25-F1)
	})
}

// CancelOrder cancels an order before its window starts. Only the creator account may do it, with the key and not while
// acting as another account. Admin has no separate cancel (BR14, AB9). The steps that wait close as SKIPPED, so the
// order leaves the queue, and the active-window reader of T60 answers none from the commit on (AC18).
func (s *Service) CancelOrder(ctx context.Context, actor Actor, in CancelInput) (store.OvertimeOrder, error) {
	return s.runTransition(ctx, actor, in.CommandInput, transition{
		operation: OperationCancel,
		authorize: func(o store.OvertimeOrder) error {
			if !actor.Scope.Allows(o.CompanyID) {
				return httpx.NotFound("Perintah lembur tidak ditemukan", "")
			}
			if !cancelIdentityOK(o, actor.AccountID, in.HoldsCreateKey, in.ActAs) {
				return httpx.Forbidden("Hanya pembuat perintah lembur yang dapat membatalkannya", "")
			}
			return nil
		},
		needs: func(o store.OvertimeOrder) error {
			// The three parts of CanCancel run in the order of the answers: identity (403) in authorize, status (409) here,
			// and the window start (409) in runTransition. can_cancel and this call cannot drift apart (A2).
			if !cancelStatusOK(o.Status) {
				return errConflict(CodeAlreadyDecided, "Perintah lembur sudah selesai dan tidak bisa dibatalkan")
			}
			return nil
		},
		apply: func(ctx context.Context, q *store.Queries, o store.OvertimeOrder, now time.Time, _ string) (int64, error) {
			return q.CancelOrder(ctx, store.CancelOrderParams{ID: o.ID, ExpectedVersion: in.ExpectedVersion, Now: pgTime(now)})
		},
		logText:    func(o store.OvertimeOrder) string { return "Membatalkan perintah lembur " + o.Reference },
		closeSteps: true,
	})
}

// ownOrder lets only the employee of the order pass. Any other account gets 404 (AB6, S05).
func ownOrder(actor Actor) func(store.OvertimeOrder) error {
	return func(o store.OvertimeOrder) error {
		if actor.EmployeeID == "" || o.EmployeeID != actor.EmployeeID {
			return httpx.NotFound("Perintah lembur tidak ditemukan", "")
		}
		return nil
	}
}

func needsStatus(status string, otherwise error) func(store.OvertimeOrder) error {
	return func(o store.OvertimeOrder) error {
		if o.Status != status {
			return otherwise
		}
		return nil
	}
}

// runTransition runs one command in one transaction: read, authorize, lock, replay by the command key, version, status,
// window start, the conditional write, the command row, and the activity line (S02, S11, D12). The checks after the lock
// read the locked row, so a parallel call sees the result of the first one.
func (s *Service) runTransition(ctx context.Context, actor Actor, in CommandInput, t transition) (store.OvertimeOrder, error) {
	if in.Key == "" {
		return store.OvertimeOrder{}, fieldIssue("idempotency_key", "Kunci permintaan wajib diisi")
	}
	var out store.OvertimeOrder
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		order, err := q.GetOrder(ctx, in.OrderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("Perintah lembur tidak ditemukan", "")
		}
		if err != nil {
			return fmt.Errorf("overtime: read order: %w", err)
		}
		if err := t.authorize(order); err != nil {
			return err
		}
		if order, err = q.LockOrder(ctx, in.OrderID); err != nil {
			return fmt.Errorf("overtime: lock order: %w", err)
		}

		hash := commandHash(t.operation, order.ID, append([]string{strconv.Itoa(int(in.ExpectedVersion))}, t.hashParts...)...)
		replayed, err := s.replayCommand(ctx, q, actor.AccountID, t.operation, in.Key, hash)
		if err != nil {
			return err
		}
		if replayed {
			out = order
			return nil
		}

		now := s.now()
		if order.RowVersion != in.ExpectedVersion {
			return errConflict(CodeStaleVersion, "Perintah lembur sudah berubah. Muat ulang halaman")
		}
		if err := t.needs(order); err != nil {
			return err
		}
		if !windowNotStarted(order, now) {
			return errConflict(CodeOrderStarted, "Jendela lembur sudah dimulai")
		}
		rows, err := t.apply(ctx, q, order, now, actor.AccountID)
		if err != nil {
			return fmt.Errorf("overtime: %s: %w", t.operation, err)
		}
		if rows == 0 {
			return errConflict(CodeStaleVersion, "Perintah lembur sudah berubah. Muat ulang halaman")
		}
		if t.closeSteps {
			if _, err := q.SkipOpenSteps(ctx, store.SkipOpenStepsParams{OrderID: order.ID, Now: pgTime(now)}); err != nil {
				return fmt.Errorf("overtime: close steps: %w", err)
			}
		}
		if _, err := q.InsertCommand(ctx, store.InsertCommandParams{
			ActorAccountID: actor.AccountID, Operation: t.operation, IdempotencyKey: in.Key, RequestHash: hash, TargetID: order.ID,
		}); err != nil {
			return mapCommandWriteError(err)
		}
		if err := s.activity.LogTxCompanies(ctx, tx, []string{order.CompanyID}, activity.Update, t.logText(order)); err != nil {
			return err
		}
		if out, err = q.GetOrder(ctx, order.ID); err != nil {
			return fmt.Errorf("overtime: read order: %w", err)
		}
		return nil
	})
	return out, err
}

// replayCommand reads the stored command of the key. found is true for the same body: the caller answers the current
// state and writes nothing again. Another body or another target gives 409 (S11).
func (s *Service) replayCommand(ctx context.Context, q *store.Queries, accountID, operation, key string, hash []byte) (bool, error) {
	found, _, err := s.replayStored(ctx, q, accountID, operation, key, hash)
	return found, err
}

// replayStored is replayCommand that also returns the stored result of the first answer ("" when the command stored none).
func (s *Service) replayStored(ctx context.Context, q *store.Queries, accountID, operation, key string, hash []byte) (bool, string, error) {
	cmd, err := q.GetCommand(ctx, store.GetCommandParams{ActorAccountID: accountID, Operation: operation, IdempotencyKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("overtime: read command: %w", err)
	}
	if string(cmd.RequestHash) != string(hash) {
		return false, "", errIdempotencyConflict()
	}
	return true, cmd.ResultRef.String, nil
}
