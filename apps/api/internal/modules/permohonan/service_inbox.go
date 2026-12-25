package permohonan

// The approval queue read (plan T48; docs/modules/permohonan/api.md → GET /inbox, flow.md → queue merge, README BR20,
// AC20, AC25, AC31, AC34, AC36, AC37).
//
//   - Tab "waiting": the steps that name the caller, plus the items of the registered sources. The caller needs a
//     permohonan key or a key of a source. Each source cuts its rows by its own keys.
//   - Tab "team": the requests of the whole subordinate tree, read only. It needs permohonan:approve on the server
//     (403 otherwise), so a holder of the HR step key alone learns nothing about a tree.
//
// Every read applies the company access list of the caller now. A row out of scope is not in the list (the detail
// route answers 404, plan T51). The merge itself is service_inbox_merge.go.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// inboxResult is one page of the queue. The counts are nil by the rules of api.md.
type inboxResult struct {
	Tab          string
	Rows         []queueRow
	Page         *int
	Take         int
	Total        *int
	WaitingCount *int
	TeamCount    *int
	Partial      bool
	// Failed holds the response names of the failed sources.
	Failed     []string
	NextCursor string
}

// ListInbox returns one page of the queue of the caller.
func (s *service) ListInbox(ctx context.Context, user auth.User, in inboxInput) (inboxResult, error) {
	tab := in.Tab
	if tab == "" {
		tab = tabWaiting
	}
	holdsApprove := rbac.HasPerm(user, rbac.PermohonanApprove)
	switch tab {
	case tabTeam:
		if !holdsApprove {
			return inboxResult{}, httpx.Forbidden("Anda tidak berhak membuka daftar tim", "")
		}
	case tabWaiting:
		if !rbac.HasAnyPerm(user, rbac.PermohonanApprove, rbac.PermohonanHrStepApprove, rbac.OvertimeOrderApprove, rbac.OvertimeHrStepApprove) {
			return inboxResult{}, httpx.Forbidden("Anda tidak berhak membuka antrean persetujuan", "")
		}
	default:
		return inboxResult{}, errValidation("TAB", "Tab harus waiting atau team", "tab")
	}
	req, err := newInboxQuery(in)
	if err != nil {
		return inboxResult{}, err
	}

	q := store.New(s.Pool)
	employeeID, err := q.GetEmployeeIDByAccount(ctx, db.TextOrNull(user.ID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return inboxResult{}, fmt.Errorf("permohonan: read caller employee: %w", err)
	}
	scope, err := rbac.CompanyScope(ctx, s.Pool, user)
	if err != nil {
		return inboxResult{}, err
	}
	depth, err := s.teamDepth(ctx, holdsApprove, employeeID)
	if err != nil {
		return inboxResult{}, err
	}

	own := &permohonanQueue{
		q: q, tab: tab, scope: scope, accountID: user.ID, employeeID: employeeID,
		holdsApprove: holdsApprove, stepKeys: user.Perms, depth: depth,
	}
	if tab == tabTeam {
		own.filter, err = teamFilter(in)
		if err != nil {
			return inboxResult{}, err
		}
	}
	caller := approvalinbox.Caller{
		AccountID: user.ID, EmployeeID: employeeID, Permissions: user.Perms, AllCompanies: scope.All, CompanyIDs: scope.IDs,
	}
	external := s.externalSources(user, caller)
	ownOpen := holdsApprove || rbac.HasPerm(user, rbac.PermohonanHrStepApprove)

	var sources []queueSource
	switch {
	case tab == tabTeam:
		sources = []queueSource{own}
	case ownOpen:
		sources = append([]queueSource{own}, external...)
	default:
		sources = external
	}
	page, err := mergeQueue(ctx, sources, req)
	if err != nil {
		return inboxResult{}, err
	}

	out := inboxResult{Tab: tab, Rows: page.Rows, Page: page.Page, Take: req.Take, Total: page.Total, Partial: page.Partial, Failed: labels(page.Failed)}
	if page.Next != nil {
		out.NextCursor = encodeCursor(*page.Next)
	}
	if out.Failed == nil {
		out.Failed = []string{}
	}
	if err := s.fillNames(ctx, q, out.Rows); err != nil {
		return inboxResult{}, err
	}
	if err := s.tabCounts(ctx, &out, own, ownOpen, external, in); err != nil {
		return inboxResult{}, err
	}
	return out, nil
}

// teamDepth reads the subordinate tree once. Only a holder of the queue key has a tab "team" and a team count. A caller
// without an employee (an admin account) has no tree.
func (s *service) teamDepth(ctx context.Context, holdsApprove bool, employeeID string) (map[string]int, error) {
	depth := map[string]int{}
	if !holdsApprove || employeeID == "" {
		return depth, nil
	}
	read := s.Subordinates
	if read == nil {
		read = placement.SubordinateTree
	}
	tree, err := read(ctx, s.Pool, employeeID, s.Now().UTC())
	if err != nil {
		return nil, fmt.Errorf("permohonan: read subordinate tree: %w", err)
	}
	for _, sub := range tree {
		depth[sub.EmployeeID] = sub.Depth
	}
	return depth, nil
}

// externalSources returns the registered sources that the caller may read.
func (s *service) externalSources(user auth.User, caller approvalinbox.Caller) []queueSource {
	if s.Inbox == nil {
		return nil
	}
	var out []queueSource
	for _, src := range s.Inbox.Sources() {
		if keys, ok := sourceKeys[src.Kind()]; ok && !rbac.HasAnyPerm(user, keys...) {
			continue
		}
		out = append(out, registrySource{src: src, d: s.Pool, caller: caller})
	}
	return out
}

// tabCounts sets waiting_count and team_count by the rules of api.md: waiting_count is nil whenever the page is partial
// or a source count fails, and never a partial sum; team_count is nil without permohonan:approve. The count of the
// open tab comes from the page when no filter changes it. The other one is counted without a filter.
func (s *service) tabCounts(ctx context.Context, out *inboxResult, own *permohonanQueue, ownOpen bool, external []queueSource, in inboxInput) error {
	filtered := in.Status != "" || in.Kind != "" || in.EmployeeID != "" || in.From != nil || in.To != nil
	if own.tab == tabWaiting && !out.Partial {
		out.WaitingCount = out.Total
	} else if !out.Partial {
		waiting := *own
		waiting.tab = tabWaiting
		sources := external
		if ownOpen {
			sources = append([]queueSource{&waiting}, external...)
		}
		sum, failed, err := sumCounts(ctx, sources)
		if err != nil {
			return err
		}
		if len(failed) > 0 {
			// A failed count makes the page partial: no waiting_count, no next cursor, the client repeats it (T48, AC36).
			out.Partial, out.NextCursor = true, ""
			out.Failed = appendMissing(out.Failed, labels(failed)...)
		}
		out.WaitingCount = sum
	}
	if !own.holdsApprove {
		return nil
	}
	if own.tab == tabTeam && !filtered {
		out.TeamCount = out.Total
		return nil
	}
	team := *own
	team.tab = tabTeam
	team.filter = inboxFilter{}
	n, err := team.Count(ctx)
	if err != nil {
		return err
	}
	out.TeamCount = &n
	return nil
}

// sumCounts adds the counts of the sources. A failed source that is not own gives a nil sum and its name: never a sum of
// the sources that answered. A failed own source fails the request, as it does in mergeQueue.
func sumCounts(ctx context.Context, sources []queueSource) (*int, []string, error) {
	total := 0
	var failed []string
	for _, src := range sources {
		n, err := src.Count(ctx)
		if err != nil {
			if src.Own() {
				return nil, nil, fmt.Errorf("permohonan: queue source %s: %w", src.Name(), err)
			}
			failed = append(failed, src.Name())
			continue
		}
		total += n
	}
	if len(failed) > 0 {
		return nil, failed, nil
	}
	return &total, nil, nil
}

// appendMissing adds each name that the list does not hold yet.
func appendMissing(list []string, names ...string) []string {
	for _, n := range names {
		if !slices.Contains(list, n) {
			list = append(list, n)
		}
	}
	return list
}

// teamFilter reads the filters of the tab "team". The values are the enums of the contract; the request validator
// refused any other value, and the database enum refuses it again.
func teamFilter(in inboxInput) (inboxFilter, error) {
	var f inboxFilter
	if in.Status != "" {
		switch st := store.PermohonanStatus(in.Status); st {
		case store.PermohonanStatusPENDING, store.PermohonanStatusAPPROVED, store.PermohonanStatusREJECTED,
			store.PermohonanStatusCANCELLED, store.PermohonanStatusEXPIRED:
			f.Status = store.NullPermohonanStatus{PermohonanStatus: st, Valid: true}
		default:
			return inboxFilter{}, errValidation("STATUS", "Status tidak dikenal", "status")
		}
	}
	if in.Kind != "" {
		switch k := store.PermohonanKind(in.Kind); k {
		case store.PermohonanKindTIMEOFF, store.PermohonanKindDAYCHANGE, store.PermohonanKindATTENDANCE, store.PermohonanKindCANCELLATION:
			f.Kind = store.NullPermohonanKind{PermohonanKind: k, Valid: true}
		default:
			return inboxFilter{}, errValidation("KIND", "Jenis tidak dikenal", "kind")
		}
	}
	f.EmployeeID = db.TextOrNull(in.EmployeeID)
	if in.From != nil {
		f.From.Time, f.From.Valid = *in.From, true
	}
	if in.To != nil {
		f.To.Time, f.To.Valid = *in.To, true
	}
	return f, nil
}

// fillNames gives each row of another source the name of its employee, with one statement for the page.
func (s *service) fillNames(ctx context.Context, q *store.Queries, rows []queueRow) error {
	var missing []string
	for _, r := range rows {
		if r.EmployeeName == "" && r.Item.EmployeeID != "" {
			missing = append(missing, r.Item.EmployeeID)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	names, err := q.ListEmployeeNames(ctx, missing)
	if err != nil {
		return fmt.Errorf("permohonan: read queue names: %w", err)
	}
	byID := make(map[string]string, len(names))
	for _, n := range names {
		byID[n.ID] = n.FullName
	}
	for i := range rows {
		if rows[i].EmployeeName == "" {
			rows[i].EmployeeName = byID[rows[i].Item.EmployeeID]
		}
	}
	return nil
}

// labels maps source names to the names of the response.
func labels(names []string) []string {
	var out []string
	for _, n := range names {
		if l, ok := sourceLabels[n]; ok {
			n = l
		}
		out = append(out, n)
	}
	return out
}
