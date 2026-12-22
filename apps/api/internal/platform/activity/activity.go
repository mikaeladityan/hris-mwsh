// Package activity writes the activity log (table logging_activities). It is the one writer that
// every module uses (T9; T14 replaces the local copies of the parallel sub-tracks).
//
// The entry names the real actor. In an act-as session (ADR 0007) the request user is the target and
// Act names the real actor: the entry then carries the email of the actor, and the description starts
// with "[act-as <target email>] " (BR12). A description over the column (255 characters) loses its
// end: 252 characters and "..." (the cut of the TypeScript logActivity).
//
// Writer satisfies middleware.ActivityWriter, so the guard can log the end of an act-as session.
package activity

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"unicode"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// The values of the LogActivities enum.
const (
	Create = "CREATE"
	Update = "UPDATE"
	Delete = "DELETE"
	Clean  = "CLEAN"
	Login  = "LOGIN"
	Logout = "LOGOUT"
)

// MaxDescription is the width of logging_activities.description, in characters. A module that
// splits a long text over several entries sizes each part with it.
const MaxDescription = 255

const (
	maxDescription = MaxDescription
	cutKeep        = 252
	cutSuffix      = "..."
)

// Writer writes activity log entries. The zero value is not usable: build one with New.
type Writer struct {
	db  store.DBTX
	log *slog.Logger
}

// New returns a Writer on a pool or a transaction. log may be nil.
func New(db store.DBTX, log *slog.Logger) *Writer {
	if log == nil {
		log = slog.Default()
	}
	return &Writer{db: db, log: log}
}

// identity is who an entry names: the email of the actor, and the target email of an act-as session.
type identity struct {
	email  string
	target string
}

func identityOf(ctx context.Context) (identity, bool) {
	u, ok := auth.UserFrom(ctx)
	if !ok || u.Email == "" {
		return identity{}, false
	}
	if u.Act != nil {
		return identity{email: u.Act.Email, target: u.Email}, true
	}
	return identity{email: u.Email}, true
}

// describe puts the act-as prefix first, then cuts to the column. The prefix comes first, so a long
// description loses its end, not the prefix. The count is in characters, not bytes.
func describe(target, description string) string {
	full := description
	if target != "" {
		full = "[act-as " + target + "] " + description
	}
	// A user value (a Division name, an email) may hold a line break or a NUL byte (S2-F6, L139, S26).
	// A control character would forge a line on a log screen or in a CSV export.
	full = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, full)
	runes := []rune(full)
	if len(runes) <= maxDescription {
		return full
	}
	return string(runes[:cutKeep]) + cutSuffix
}

func (w *Writer) write(ctx context.Context, db store.DBTX, id identity, activity, description string) error {
	err := store.New(db).InsertActivity(ctx, store.InsertActivityParams{
		Email:       id.email,
		Activity:    store.LogActivities(activity),
		Description: describe(id.target, description),
	})
	if err != nil {
		return fmt.Errorf("activity: write %s entry: %w", activity, err)
	}
	return nil
}

// distinctCompanies drops empty and repeated company ids and keeps the order of the first sighting.
func distinctCompanies(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// writeCompanies writes one row per distinct company in one INSERT ... unnest statement (BR-L1, N4). An
// empty list writes one untagged row, as write does.
func (w *Writer) writeCompanies(ctx context.Context, db store.DBTX, id identity, companyIDs []string, activity, description string) error {
	companies := distinctCompanies(companyIDs)
	if len(companies) == 0 {
		return w.write(ctx, db, id, activity, description)
	}
	err := store.New(db).InsertActivityCompanies(ctx, store.InsertActivityCompaniesParams{
		Email:       id.email,
		Activity:    store.LogActivities(activity),
		Description: describe(id.target, description),
		CompanyIds:  companies,
	})
	if err != nil {
		return fmt.Errorf("activity: write %s entry for %d companies: %w", activity, len(companies), err)
	}
	return nil
}

// LogCompanies is Log with the companies the action touched: one row per company, the same text and
// actor. An empty list writes one untagged row. It is fail-safe like Log.
func (w *Writer) LogCompanies(ctx context.Context, companyIDs []string, activity, description string) {
	id, ok := identityOf(ctx)
	if !ok {
		w.log.WarnContext(ctx, "activity log entry skipped: no request user", "activity", activity)
		return
	}
	if err := w.writeCompanies(context.WithoutCancel(ctx), w.db, id, companyIDs, activity, description); err != nil {
		w.log.ErrorContext(ctx, "failed to write activity log", "activity", activity, "error", err.Error())
	}
}

// LogTxCompanies is LogTx with the companies the action touched, in the caller's transaction, so a
// rollback removes every row. It returns the error.
func (w *Writer) LogTxCompanies(ctx context.Context, tx store.DBTX, companyIDs []string, activity, description string) error {
	id, ok := identityOf(ctx)
	if !ok {
		return fmt.Errorf("activity: no request user in the context for a %s entry", activity)
	}
	return w.writeCompanies(ctx, tx, id, companyIDs, activity, description)
}

// LogAsTxCompanies is LogAsTx with the companies the action touched.
func (w *Writer) LogAsTxCompanies(ctx context.Context, tx store.DBTX, actorEmail, actAsTarget string, companyIDs []string, activity, description string) error {
	return w.writeCompanies(ctx, tx, identity{email: actorEmail, target: actAsTarget}, companyIDs, activity, description)
}

// Log writes one entry for the request user, named in ctx by authenticate. It is fail-safe: a failure is
// logged and never breaks the request. A context without a request user writes nothing.
func (w *Writer) Log(ctx context.Context, activity, description string) {
	id, ok := identityOf(ctx)
	if !ok {
		w.log.WarnContext(ctx, "activity log entry skipped: no request user", "activity", activity)
		return
	}
	// The entry outlives the request: a client that leaves must not lose the entry of a committed write.
	if err := w.write(context.WithoutCancel(ctx), w.db, id, activity, description); err != nil {
		w.log.ErrorContext(ctx, "failed to write activity log", "activity", activity, "error", err.Error())
	}
}

// LogAs writes one entry for a caller that has no request user, such as a job that carries the
// identity it was queued with. actAsTarget is the account acted as, or "" outside an act-as session.
// It returns the error: the caller decides whether a failure matters.
func (w *Writer) LogAs(ctx context.Context, actorEmail, actAsTarget, activity, description string) error {
	return w.write(ctx, w.db, identity{email: actorEmail, target: actAsTarget}, activity, description)
}

// LogAsTx is LogAs in the caller's transaction, so a rollback removes the entry.
func (w *Writer) LogAsTx(ctx context.Context, tx store.DBTX, actorEmail, actAsTarget, activity, description string) error {
	return w.write(ctx, tx, identity{email: actorEmail, target: actAsTarget}, activity, description)
}

// LogTx writes one entry for the request user in the caller's transaction, so a rollback removes it.
// It returns the error: the caller decides whether the entry may fail the transaction.
func (w *Writer) LogTx(ctx context.Context, tx store.DBTX, activity, description string) error {
	id, ok := identityOf(ctx)
	if !ok {
		return fmt.Errorf("activity: no request user in the context for a %s entry", activity)
	}
	return w.write(ctx, tx, id, activity, description)
}

// LogFor writes one entry for an actor who has no request user: login, logout, and the end of an
// act-as session on the expiry path. It satisfies middleware.ActivityWriter.
func (w *Writer) LogFor(ctx context.Context, actorEmail, activity, description string) error {
	return w.write(ctx, w.db, identity{email: actorEmail}, activity, description)
}
