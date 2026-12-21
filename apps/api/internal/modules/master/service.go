package master

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/master/store"
	platformdb "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// listMasterUsers returns one page of the thin user list and the total row count. Two statements, whatever the page size.
func listMasterUsers(ctx context.Context, db store.DBTX, q listQuery) ([]contract.ResponseMasterUser, int, error) {
	queries := store.New(db)
	search := platformdb.SubstringSearchText(q.search)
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
