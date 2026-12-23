package announcement

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Messages of the 404 answers. An unknown id and an out-of-scope id use the same text, so the answer never tells the
// two apart (BR7, BR27, AB8).
const (
	msgAnnouncementNotFound = "Pengumuman tidak ditemukan"
	msgCompanyNotFound      = "Perusahaan tidak ditemukan"
	msgEmployeeNotFound     = "Karyawan tidak ditemukan"
)

func notFound(message string) *httpx.AppError { return httpx.NotFound(message, "") }

// requestUser is the request user that authenticate named in the context.
func requestUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

// scopeOf is the company scope of the request user, read fresh on each call (ADR 0035 §4, S05).
func (s *Service) scopeOf(ctx context.Context, user auth.User) (rbac.Scope, error) {
	return rbac.CompanyScope(ctx, s.pool, user)
}

// announcementInScope answers 404 when the announcement is unknown, or when its audience has a company outside the
// scope, or when it has no company filter and the scope is not "all" (BR7, BR24).
func announcementInScope(ctx context.Context, q *store.Queries, scope rbac.Scope, id string) error {
	ok, err := q.IsAnnouncementInScope(ctx, store.IsAnnouncementInScopeParams{
		ID: id, HasAllCompanies: scope.All, CompanyIds: nonNilStrings(scope.IDs),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound(msgAnnouncementNotFound)
	}
	if err != nil {
		return err
	}
	if !ok.Valid || !ok.Bool {
		return notFound(msgAnnouncementNotFound)
	}
	return nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
