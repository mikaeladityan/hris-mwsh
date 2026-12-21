package master

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/master/store"
)

// likeEscaper makes a search text a plain substring in an ILIKE pattern: the backslash, % and _ lose their meaning.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func searchParam(search string) pgtype.Text {
	if search == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: likeEscaper.Replace(search), Valid: true}
}

// listMasterUsers returns one page of the thin user list and the total row count. Two statements, whatever the page size.
func listMasterUsers(ctx context.Context, db store.DBTX, q listQuery) ([]contract.ResponseMasterUser, int, error) {
	queries := store.New(db)
	search := searchParam(q.search)
	rows, err := queries.ListMasterUsers(ctx, store.ListMasterUsersParams{
		Search: search, RowOffset: int32((q.page - 1) * q.take), RowLimit: int32(q.take), //nolint:gosec // the list window caps both at 10000
	})
	if err != nil {
		return nil, 0, fmt.Errorf("master: list users: %w", err)
	}
	total, err := queries.CountMasterUsers(ctx, search)
	if err != nil {
		return nil, 0, fmt.Errorf("master: count users: %w", err)
	}
	items := make([]contract.ResponseMasterUser, len(rows))
	for i, row := range rows {
		item := contract.ResponseMasterUser{Id: row.ID, Email: row.Email, FirstName: row.FirstName}
		if row.LastName.Valid {
			item.LastName = &row.LastName.String
		}
		items[i] = item
	}
	return items, int(total), nil
}
