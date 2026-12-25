package leave

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/referencelist"
)

// CreateTypeInput is a new type: the item and its attributes. EligibleGender is empty for every gender, or FEMALE.
type CreateTypeInput struct {
	IdempotencyKey    string
	Code              string
	Name              string
	SortOrder         *int
	Deducts           string
	Paid              bool
	DocumentRule      string
	CountBasis        string
	AllowsHalfDay     bool
	ExcusesAttendance bool
	EligibleGender    string
}

// UpdateTypeInput changes a type. A nil field keeps the stored value. The code is not a field: it never changes (BR12).
// SetGender says that EligibleGender is a value, an empty one included (every gender), so a clear differs from a keep.
type UpdateTypeInput struct {
	IdempotencyKey    string
	Name              *string
	SortOrder         *int
	Deducts           *string
	Paid              *bool
	DocumentRule      *string
	CountBasis        *string
	AllowsHalfDay     *bool
	ExcusesAttendance *bool
	SetGender         bool
	EligibleGender    string
}

func (in UpdateTypeInput) isEmpty() bool {
	return in.Name == nil && in.SortOrder == nil && in.Deducts == nil && in.Paid == nil && in.DocumentRule == nil &&
		in.CountBasis == nil && in.AllowsHalfDay == nil && in.ExcusesAttendance == nil && !in.SetGender
}

// typeHash is the request hash of a command (S11). Each part has a length prefix, so a moved separator cannot give the
// same bytes.
func typeHash(parts ...string) []byte {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s;", len(p), p)
	}
	return h.Sum(nil)
}

func optText(p *string) string {
	if p == nil {
		return "-"
	}
	return "+" + *p
}

func optBool(p *bool) string {
	if p == nil {
		return "-"
	}
	return "+" + strconv.FormatBool(*p)
}

func optInt(p *int) string {
	if p == nil {
		return "-"
	}
	return "+" + strconv.Itoa(*p)
}

func validGender(v string) bool { return v == "" || v == genderFemale }

// typeWrite is the part of a command that differs: it runs in the transaction, writes the rows, and returns the id of
// the type, the kind of the activity line, and its text.
type typeWrite func(tx pgx.Tx, user auth.User) (id, kind, text string, err error)

// Create makes a type and its attributes in one transaction (BR11). A duplicate code is 409 TYPE_CODE_TAKEN. The result
// is stored under the key of the actor: the replay of the same key and body returns it with Replayed set (S11).
func (a *TypeAdmin) Create(ctx context.Context, in CreateTypeInput) (TypeResult, error) {
	user, err := requireWriter(ctx)
	if err != nil {
		return TypeResult{}, err
	}
	switch {
	case !validDeducts(in.Deducts), !validDocumentRule(in.DocumentRule), !validCountBasis(in.CountBasis), !validGender(in.EligibleGender):
		return TypeResult{}, invalidType("Atribut jenis cuti tidak valid")
	case in.IdempotencyKey == "":
		return TypeResult{}, invalidType("Kunci idempotensi wajib diisi")
	}
	sort := 0
	if in.SortOrder != nil {
		sort = *in.SortOrder
	}
	hash := typeHash(cmdTypeCreate, in.Code, in.Name, strconv.Itoa(sort), in.Deducts, strconv.FormatBool(in.Paid), in.DocumentRule,
		in.CountBasis, strconv.FormatBool(in.AllowsHalfDay), strconv.FormatBool(in.ExcusesAttendance), in.EligibleGender)
	return a.execute(ctx, user, cmdTypeCreate, in.IdempotencyKey, hash, func(tx pgx.Tx, user auth.User) (string, string, string, error) {
		item, err := referencelist.Create(ctx, tx, referencelist.NewItem{Kind: leaveTypeKind, Code: in.Code, Name: in.Name, SortOrder: sort}, user.Email)
		if err != nil {
			return "", "", "", referenceError(err)
		}
		err = store.New(tx).InsertLeaveType(ctx, store.InsertLeaveTypeParams{
			ItemID: item.ID, Deducts: in.Deducts, Paid: in.Paid, DocumentRule: in.DocumentRule, CountBasis: in.CountBasis,
			AllowsHalfDay: in.AllowsHalfDay, ExcusesAttendance: in.ExcusesAttendance,
			EligibleGender: db.TextOrNull(in.EligibleGender), UpdatedBy: db.TextOrNull(user.Email),
		})
		if err != nil {
			return "", "", "", fmt.Errorf("leave: insert leave type: %w", err)
		}
		return item.ID, activity.Create, "Membuat jenis cuti " + item.Code, nil
	})
}

// Update changes the name, the order, or an attribute of a type. An empty change is 422. A request in flight keeps its
// own copy of the type (BR12), so this write touches no request.
func (a *TypeAdmin) Update(ctx context.Context, id string, in UpdateTypeInput) (TypeResult, error) {
	user, err := requireWriter(ctx)
	if err != nil {
		return TypeResult{}, err
	}
	switch {
	case in.IdempotencyKey == "":
		return TypeResult{}, invalidType("Kunci idempotensi wajib diisi")
	case in.isEmpty():
		return TypeResult{}, invalidType("Tidak ada perubahan")
	case in.Deducts != nil && !validDeducts(*in.Deducts),
		in.DocumentRule != nil && !validDocumentRule(*in.DocumentRule),
		in.CountBasis != nil && !validCountBasis(*in.CountBasis),
		in.SetGender && !validGender(in.EligibleGender):
		return TypeResult{}, invalidType("Atribut jenis cuti tidak valid")
	}
	gender := "-"
	if in.SetGender {
		gender = "+" + in.EligibleGender
	}
	hash := typeHash(cmdTypeUpdate, id, optText(in.Name), optInt(in.SortOrder), optText(in.Deducts), optBool(in.Paid),
		optText(in.DocumentRule), optText(in.CountBasis), optBool(in.AllowsHalfDay), optBool(in.ExcusesAttendance), gender)
	return a.execute(ctx, user, cmdTypeUpdate, in.IdempotencyKey, hash, func(tx pgx.Tx, user auth.User) (string, string, string, error) {
		q := store.New(tx)
		row, err := q.GetLeaveTypeForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", "", typeNotFound()
		}
		if err != nil {
			return "", "", "", fmt.Errorf("leave: lock leave type: %w", err)
		}
		if in.Name != nil || in.SortOrder != nil {
			if _, err := referencelist.Update(ctx, tx, leaveTypeKind, id, referencelist.Change{Name: in.Name, SortOrder: in.SortOrder}, user.Email); err != nil {
				return "", "", "", referenceError(err)
			}
		}
		err = q.UpdateLeaveTypeAttributes(ctx, store.UpdateLeaveTypeAttributesParams{
			ItemID: id, Deducts: textPtr(in.Deducts), Paid: boolPtr(in.Paid), DocumentRule: textPtr(in.DocumentRule),
			CountBasis: textPtr(in.CountBasis), AllowsHalfDay: boolPtr(in.AllowsHalfDay),
			ExcusesAttendance: boolPtr(in.ExcusesAttendance), SetGender: in.SetGender,
			EligibleGender: db.TextOrNull(in.EligibleGender), UpdatedBy: db.TextOrNull(user.Email),
		})
		if err != nil {
			return "", "", "", fmt.Errorf("leave: update leave type: %w", err)
		}
		return id, activity.Update, "Mengubah jenis cuti " + row.Code, nil
	})
}

// Activate makes a closed type open to new requests again. An active type is 409 TYPE_STATE_CONFLICT.
func (a *TypeAdmin) Activate(ctx context.Context, id, idempotencyKey string) (TypeResult, error) {
	return a.toggle(ctx, id, idempotencyKey, true)
}

// Deactivate closes a type to new requests. A pending request keeps its copy, so nothing blocks it (BR12). An inactive
// type is 409 TYPE_STATE_CONFLICT.
func (a *TypeAdmin) Deactivate(ctx context.Context, id, idempotencyKey string) (TypeResult, error) {
	return a.toggle(ctx, id, idempotencyKey, false)
}

func (a *TypeAdmin) toggle(ctx context.Context, id, key string, active bool) (TypeResult, error) {
	user, err := requireWriter(ctx)
	if err != nil {
		return TypeResult{}, err
	}
	if key == "" {
		return TypeResult{}, invalidType("Kunci idempotensi wajib diisi")
	}
	op, text := cmdTypeDeactivate, "Menonaktifkan jenis cuti "
	if active {
		op, text = cmdTypeActivate, "Mengaktifkan jenis cuti "
	}
	return a.execute(ctx, user, op, key, typeHash(op, id), func(tx pgx.Tx, user auth.User) (string, string, string, error) {
		row, err := store.New(tx).GetLeaveTypeForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", "", typeNotFound()
		}
		if err != nil {
			return "", "", "", fmt.Errorf("leave: lock leave type: %w", err)
		}
		if row.Active == active {
			return "", "", "", httpx.Conflict("Jenis cuti sudah berada pada status ini", "TYPE_STATE_CONFLICT", nil)
		}
		set := referencelist.Deactivate
		if active {
			set = referencelist.Activate
		}
		if _, err := set(ctx, tx, leaveTypeKind, id, user.Email); err != nil {
			return "", "", "", referenceError(err)
		}
		return id, activity.Update, text + row.Code, nil
	})
}

// execute runs one command with its idempotency record (S11). The key is stored in the same transaction as the write, so
// a replay finds both or neither. When two transactions with one key race, the second one rolls back and reads the stored
// result: the unique key of leave_commands is the guard (D03).
func (a *TypeAdmin) execute(ctx context.Context, user auth.User, op, key string, hash []byte, write typeWrite) (TypeResult, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if res, found, err := a.replay(ctx, user, op, key, hash); err != nil || found {
			return res, err
		}
		var id string
		err := db.InTx(ctx, a.pool, func(tx pgx.Tx) error {
			var kind, text string
			var err error
			if id, kind, text, err = write(tx, user); err != nil {
				return err
			}
			if _, err = store.New(tx).InsertCommand(ctx, store.InsertCommandParams{
				ActorAccountID: user.ID, Operation: op, IdempotencyKey: key, RequestHash: hash, ResultRef: id,
			}); errors.Is(err, pgx.ErrNoRows) {
				return errCommandRaced
			} else if err != nil {
				return fmt.Errorf("leave: store the command: %w", err)
			}
			return a.activity.LogTx(ctx, tx, kind, text)
		})
		if err == nil {
			view, err := a.view(ctx, a.pool, id)
			return TypeResult{Type: view}, err
		}
		lastErr = err
		// A lost race on the key, a code that the first of two equal creates just took, or a state that the first of two
		// equal toggles just set: read the stored result once. With no stored result, the second attempt gives the same
		// error again, and the caller gets it (s37-F1).
		var app *httpx.AppError
		raced := errors.As(err, &app) && (app.Code == "TYPE_CODE_TAKEN" || app.Code == "TYPE_STATE_CONFLICT")
		if !raced && !errors.Is(err, errCommandRaced) {
			return TypeResult{}, err
		}
	}
	return TypeResult{}, lastErr
}

// replay returns the stored result of the key. The same key with another hash is 409 IDEMPOTENCY_CONFLICT.
func (a *TypeAdmin) replay(ctx context.Context, user auth.User, op, key string, hash []byte) (TypeResult, bool, error) {
	stored, err := store.New(a.pool).GetCommand(ctx, store.GetCommandParams{ActorAccountID: user.ID, Operation: op, IdempotencyKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return TypeResult{}, false, nil
	}
	if err != nil {
		return TypeResult{}, false, fmt.Errorf("leave: get the command: %w", err)
	}
	if !bytes.Equal(stored.RequestHash, hash) {
		return TypeResult{}, false, httpx.Conflict("Kunci idempotensi sudah dipakai untuk permintaan lain", "IDEMPOTENCY_CONFLICT", nil)
	}
	view, err := a.view(ctx, a.pool, stored.ResultRef)
	return TypeResult{Type: view, Replayed: true}, true, err
}

func textPtr(p *string) pgtype.Text {
	if p == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *p, Valid: true}
}

func boolPtr(p *bool) pgtype.Bool {
	if p == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *p, Valid: true}
}
