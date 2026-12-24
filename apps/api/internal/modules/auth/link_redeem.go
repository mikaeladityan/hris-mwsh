package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// codeLinkInvalid is the one code of every dead link (AA-BR6).
const codeLinkInvalid = "LINK_INVALID"

// linkInvalid is the uniform 404. The body is the same for an unknown, malformed, used, expired, voided, purpose-mismatch,
// and suspended-account link, so a caller learns nothing about which case holds (AA-AC10).
func linkInvalid() *httpx.AppError {
	return httpx.NotFound("Tautan tidak berlaku. Minta HR membuat tautan baru.", codeLinkInvalid)
}

// linkRedeemLimit counts one redeem of the client IP before the validator and the handler run: a 429 or a 503 (Redis
// down, fail closed) answers before any read, and the link stays usable (AA-BR6).
func linkRedeemLimit(l *accountlink.Limiter) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			if err := l.Redeem(r.Context(), middleware.ClientIPFrom(r.Context())); err != nil {
				return err
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}

// linkPasswordIssue is one item of the 422 details of a weak password.
type linkPasswordIssue struct {
	Code    string `json:"code"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}

// redeemed is the result of a redeem for the handler.
type redeemed struct {
	purpose accountlink.Purpose
	active  bool
}

// redeemLink sets a password with a link (AA-BR7). In order:
//  1. an unlocked pre-read: a dead link answers the uniform 404 before the policy runs, so a weak password cannot show that
//     a link is live (AA-AC33, AA-AC40);
//  2. the password policy (422 keeps the link) and the argon2id hash, both outside every lock;
//  3. one transaction under the account session lock: the atomic mark of the link decides (zero rows: 404), then the hash,
//     the flag, the period, the activation marker, every session, the audit line, and the RESET notice. A failure rolls
//     all of them back, the mark included (AA-AC39).
func (s *service) redeemLink(ctx context.Context, token, password string) (redeemed, error) {
	peek, err := s.links.Peek(ctx, s.pool, token)
	if errors.Is(err, accountlink.ErrNotRedeemable) {
		return redeemed{}, linkInvalid()
	}
	if err != nil {
		return redeemed{}, err
	}

	if violations := platformauth.PasswordPolicyViolations(password); len(violations) > 0 {
		issues := make([]linkPasswordIssue, 0, len(violations))
		for _, message := range violations {
			issues = append(issues, linkPasswordIssue{Code: "invalid_format", Path: []any{"password"}, Message: message})
		}
		return redeemed{}, httpx.Validation("Validasi gagal", issues)
	}
	hash, err := platformauth.HashPassword(password)
	if err != nil {
		return redeemed{}, err
	}

	var out redeemed
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccountSessions(ctx, peek.AccountID); err != nil {
			return err
		}
		// The decision: one statement, with the clock read after the lock wait (AA-AC7, AA-AC34).
		link, err := s.links.Redeem(ctx, tx, token)
		if errors.Is(err, accountlink.ErrNotRedeemable) {
			return linkInvalid()
		}
		if err != nil {
			return err
		}
		account, err := q.GetAccountForLinkRedeem(ctx, link.AccountID)
		if err != nil {
			return fmt.Errorf("auth: read the account of a link: %w", err)
		}
		// The password period ends before the flag clears: the CHECK of the table needs the flag while a period runs.
		if err := accountadmin.ClearPeriod(ctx, tx, link.AccountID); err != nil {
			return err
		}
		if n, err := q.SetPasswordFromLink(ctx, store.SetPasswordFromLinkParams{ID: link.AccountID, Password: hash}); err != nil {
			return err
		} else if n == 0 {
			return linkInvalid()
		}
		// Every session ends with the existing reason ADMIN_RESET (A12 option 1). An old account may hold live sessions
		// under its import password, so this is no no-op for ACTIVATE (AA-AC40).
		if err := accountadmin.ResetSessions(ctx, tx, link.AccountID); err != nil {
			return err
		}
		if err := s.logLinkRedeem(ctx, tx, q, account, link); err != nil {
			return err
		}
		if link.Purpose == accountlink.PurposeReset {
			if err := s.pusher.InsertAndPush(ctx, tx, s.now(), []string{link.AccountID},
				"Kata sandi akun Anda diubah",
				"Kata sandi akun Anda diubah lewat tautan reset. Jika bukan Anda, hubungi HR.", ""); err != nil {
				return err
			}
		}
		out = redeemed{purpose: link.Purpose, active: string(account.Status) == "ACTIVE"}
		return nil
	})
	if err != nil {
		return redeemed{}, err
	}
	return out, nil
}

// logLinkRedeem writes the audit line inside the transaction, so a rollback removes it (AA-BR11). The actor is the account
// itself: the route has no token. One row per company of the account access list, all with the same link id; the companies
// never come from the employee row. The line holds no token and no password.
func (s *service) logLinkRedeem(ctx context.Context, tx pgx.Tx, q *store.Queries, account store.GetAccountForLinkRedeemRow, link accountlink.Redeemable) error {
	companies, err := q.ListAccountCompanyIDs(ctx, link.AccountID)
	if err != nil {
		return fmt.Errorf("auth: list the companies of an account: %w", err)
	}
	// The line holds the link expiry, and the employee number when an employee owns the account (AA-AC17).
	description := fmt.Sprintf("Password set with a %s account link (link %s, account %s, expires %s",
		link.Purpose, link.ID, link.AccountID, link.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z"))
	if account.EmployeeNumber.Valid {
		description += ", employee " + account.EmployeeNumber.String
	}
	description += ")"
	email := account.Email
	return s.activity.LogAsTxCompanies(ctx, tx, email, "", companies, activity.Update, description)
}

func (h *handler) redeemLink(w http.ResponseWriter, r *http.Request) error {
	// The validator checked the shape (43 characters, 8 to 128) before this handler runs.
	var in contract.RequestAuthLinkRedeem
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	res, err := h.svc.redeemLink(r.Context(), in.Token, in.Password)
	if err != nil {
		return err
	}
	// No token and no cookie: the page opens the sign-in page next (AA-BR8).
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseAuthLinkRedeem{
		Purpose: contract.AccountLinkPurpose(res.purpose), AccountActive: res.active,
	})
	return nil
}
