package schedule

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// AssignmentImportLimits reads the row cap and the file size of BR45 from Settings at the global level. The code
// holds no limit (BR20): a value outside the platform ceiling is a configuration fault, not a user error.
func (s *Service) AssignmentImportLimits(ctx context.Context) (csvimport.Limits, error) {
	today := dayOf(s.now().In(s.zone))
	rows, err := s.settingInt(ctx, s.pool, plannedwork.KeyImportMaxRows, "", "", today)
	if err != nil {
		return csvimport.Limits{}, err
	}
	size, err := s.settingInt(ctx, s.pool, plannedwork.KeyImportMaxFileBytes, "", "", today)
	if err != nil {
		return csvimport.Limits{}, err
	}
	lim := csvimport.Limits{MaxBytes: int64(size), MaxRows: rows}
	if err := lim.Check(); err != nil {
		return csvimport.Limits{}, fmt.Errorf("schedule import limits: %w", err)
	}
	return lim, nil
}

// PreviewAssignmentImport checks every row of the table and stores a `previewed` run of the actor (BR40 to BR42). It
// writes no assignment. It reads the database in a fixed number of batched queries, however many rows the file has
// (D09). A row with an error does not stop the preview: it is listed, and the other rows stay valid (Q-I2). The run
// keeps the valid rows in file order.
func (s *Service) PreviewAssignmentImport(ctx context.Context, table *csvimport.Table) (contract.ScheduleAssignmentImportPreview, error) {
	var none contract.ScheduleAssignmentImportPreview
	user, err := requestUser(ctx)
	if err != nil {
		return none, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return none, err
	}
	rows := make([]assignmentImportRow, len(table.Rows))
	for i, r := range table.Rows {
		rows[i] = assignmentRowOf(table, r)
	}
	q := store.New(s.pool)
	lk, err := loadAssignmentLookups(ctx, q, scope, rows)
	if err != nil {
		return none, err
	}

	issues := csvimport.NewIssues(0)
	var candidates []*resolvedAssignmentRow
	for i, r := range table.Rows {
		before := issues.Total()
		csvimport.CheckRow(table, r, issues)
		if issues.Total() > before {
			continue // a formula character: the row is not read any further (AB12)
		}
		if c := lk.resolve(rows[i], issues); c != nil {
			candidates = append(candidates, c)
		}
	}
	accepted, closeCount, err := s.compareAssignmentRows(ctx, q, candidates, issues)
	if err != nil {
		return none, err
	}
	return s.storeAssignmentPreview(ctx, user.ID, table, accepted, closeCount, issues)
}

// resolvedAssignmentRow is a row whose cells are valid and whose names are resolved to ids. The checks that compare
// rows with each other and with the database follow (compareAssignmentRows).
type resolvedAssignmentRow struct {
	row   assignmentImportRow
	item  assignmentImportItem
	from  time.Time
	until *time.Time
}

// assignmentLookups holds the batched reads of the preview. Every map is read-only after loadAssignmentLookups.
type assignmentLookups struct {
	scope     rbac.Scope
	companies map[string]string                           // upper-case code → id, only a company of the access list
	patterns  map[[2]string]string                        // company id, lower-case name → pattern id
	locations map[[2]string]string                        // company id, upper-case code → location id
	employees map[string]store.ImportEmployeesByNumberRow // upper-case number → employee
	types     map[string]string                           // upper-case code → employee type id
	divisions map[string][]string                         // lower-case name → ids
	positions map[string][]string                         // lower-case name → ids
}

// loadAssignmentLookups reads each kind of key once. The company read comes first: the patterns and the locations are
// read only for the companies of the access list, so a company outside it never shows (S05, AB14).
func loadAssignmentLookups(ctx context.Context, q *store.Queries, scope rbac.Scope, rows []assignmentImportRow) (*assignmentLookups, error) {
	lk := &assignmentLookups{
		scope: scope, companies: map[string]string{}, patterns: map[[2]string]string{}, locations: map[[2]string]string{},
		employees: map[string]store.ImportEmployeesByNumberRow{}, types: map[string]string{},
		divisions: map[string][]string{}, positions: map[string][]string{},
	}
	var companyCodes, patternNames, locationCodes, employeeNumbers, typeCodes, divisionNames, positionNames []string
	for _, r := range rows {
		companyCodes = appendKey(companyCodes, codeKey(r.Company))
		patternNames = appendKey(patternNames, nameKey(r.Pattern))
		switch contract.ScheduleTargetLevel(strings.ToUpper(r.Level)) {
		case contract.ScheduleTargetLevelLOCATION:
			locationCodes = appendKey(locationCodes, codeKey(r.Target))
		case contract.ScheduleTargetLevelEMPLOYEE:
			employeeNumbers = appendKey(employeeNumbers, codeKey(r.Target))
		case contract.ScheduleTargetLevelEMPLOYEETYPE:
			typeCodes = appendKey(typeCodes, codeKey(r.Target))
		case contract.ScheduleTargetLevelDIVISION:
			divisionNames = appendKey(divisionNames, nameKey(r.Target))
		case contract.ScheduleTargetLevelPOSITION:
			positionNames = appendKey(positionNames, nameKey(r.Target))
		}
	}

	var companyIDs []string
	if len(companyCodes) > 0 {
		found, err := q.ImportCompaniesByCode(ctx, companyCodes)
		if err != nil {
			return nil, fmt.Errorf("read companies: %w", err)
		}
		for _, c := range found {
			if scope.Allows(c.ID) {
				lk.companies[c.Code] = c.ID
				companyIDs = append(companyIDs, c.ID)
			}
		}
	}
	if len(companyIDs) > 0 && len(patternNames) > 0 {
		found, err := q.ImportPatternsByName(ctx, store.ImportPatternsByNameParams{CompanyIds: companyIDs, Names: patternNames})
		if err != nil {
			return nil, fmt.Errorf("read patterns: %w", err)
		}
		for _, p := range found {
			lk.patterns[[2]string{p.CompanyID, p.NameKey}] = p.ID
		}
	}
	if len(companyIDs) > 0 && len(locationCodes) > 0 {
		found, err := q.ImportLocationsByCode(ctx, store.ImportLocationsByCodeParams{CompanyIds: companyIDs, Codes: locationCodes})
		if err != nil {
			return nil, fmt.Errorf("read locations: %w", err)
		}
		for _, l := range found {
			lk.locations[[2]string{l.CompanyID, l.Code}] = l.ID
		}
	}
	if len(employeeNumbers) > 0 {
		found, err := q.ImportEmployeesByNumber(ctx, employeeNumbers)
		if err != nil {
			return nil, fmt.Errorf("read employees: %w", err)
		}
		for _, e := range found {
			lk.employees[e.EmployeeNumber] = e
		}
	}
	if len(typeCodes) > 0 {
		found, err := q.ImportEmployeeTypesByCode(ctx, typeCodes)
		if err != nil {
			return nil, fmt.Errorf("read employee types: %w", err)
		}
		for _, t := range found {
			lk.types[t.Code] = t.ID
		}
	}
	if len(divisionNames) > 0 {
		found, err := q.ImportDivisionsByName(ctx, divisionNames)
		if err != nil {
			return nil, fmt.Errorf("read divisions: %w", err)
		}
		for _, d := range found {
			lk.divisions[d.NameKey] = append(lk.divisions[d.NameKey], d.ID)
		}
	}
	if len(positionNames) > 0 {
		found, err := q.ImportPositionsByName(ctx, positionNames)
		if err != nil {
			return nil, fmt.Errorf("read positions: %w", err)
		}
		for _, p := range found {
			lk.positions[p.NameKey] = append(lk.positions[p.NameKey], p.ID)
		}
	}
	return lk, nil
}

// appendKey adds a non-empty key once. The key lists are short, so a linear check keeps the code simple.
func appendKey(list []string, key string) []string {
	if key == "" || slices.Contains(list, key) {
		return list
	}
	return append(list, key)
}

// parseImportDay reads a strict YYYY-MM-DD date (BR41).
func parseImportDay(s string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, s)
	return d, err == nil
}

// resolve checks the cells of one row and resolves its names. It adds one issue and answers nil for the first fault
// of the row, so a row never lists more than one message (AC88). The checks that need the database state or the
// other rows come after (compareAssignmentRows).
func (lk *assignmentLookups) resolve(r assignmentImportRow, issues *csvimport.Issues) *resolvedAssignmentRow {
	fail := func(column, code string) *resolvedAssignmentRow {
		issues.Add(csvimport.Issue{Row: r.Number, Column: column, Code: code, Severity: csvimport.SeverityError})
		return nil
	}
	for _, c := range []struct{ name, value string }{
		{colCompanyCode, r.Company}, {colPatternName, r.Pattern}, {colTargetLevel, r.Level}, {colValidFrom, r.From},
	} {
		if c.value == "" {
			return fail(c.name, issueRequiredMissing)
		}
	}
	level := contract.ScheduleTargetLevel(strings.ToUpper(r.Level))
	if !slices.Contains(assignmentImportLevels, level) {
		return fail(colTargetLevel, issueLevelInvalid)
	}
	switch {
	case level == contract.ScheduleTargetLevelCOMPANY && r.Target != "":
		return fail(colTarget, issueTargetNotAllowed)
	case level != contract.ScheduleTargetLevelCOMPANY && r.Target == "":
		return fail(colTarget, issueTargetRequired)
	}
	from, ok := parseImportDay(r.From)
	if !ok {
		return fail(colValidFrom, issueDateInvalid)
	}
	var until *time.Time
	if r.Until != "" {
		u, ok := parseImportDay(r.Until)
		if !ok {
			return fail(colValidUntil, issueDateInvalid)
		}
		until = &u
	}
	if !untilAfterFrom(from, until) {
		return fail(colValidUntil, issuePeriodInvalid)
	}

	// An unknown code and a company outside the access list give the same issue (S05, AC92).
	companyID, ok := lk.companies[codeKey(r.Company)]
	if !ok {
		return fail(colCompanyCode, issueCompanyNotFound)
	}
	patternID, ok := lk.patterns[[2]string{companyID, nameKey(r.Pattern)}]
	if !ok {
		return fail(colPatternName, issuePatternNotFound)
	}
	targetID, code := lk.targetOf(level, r.Target, companyID)
	if code != "" {
		return fail(colTarget, code)
	}

	item := assignmentImportItem{
		Row: r.Number, CompanyID: companyID, PatternID: patternID, Level: string(level), TargetID: targetID,
		From: from.Format(time.DateOnly),
	}
	if until != nil {
		item.Until = until.Format(time.DateOnly)
	}
	return &resolvedAssignmentRow{row: r, item: item, from: from, until: until}
}

// targetOf resolves the target of a row to its id (empty for COMPANY). It answers an issue code when the target is
// not usable. A division and a position have no company: they are global lists, as in the manual create (BR3).
func (lk *assignmentLookups) targetOf(level contract.ScheduleTargetLevel, target, companyID string) (string, string) {
	one := func(ids []string) (string, string) {
		switch len(ids) {
		case 0:
			return "", issueTargetNotFound
		case 1:
			return ids[0], ""
		}
		return "", issueTargetAmbiguous
	}
	switch level {
	case contract.ScheduleTargetLevelLOCATION:
		if id, ok := lk.locations[[2]string{companyID, codeKey(target)}]; ok {
			return id, ""
		}
	case contract.ScheduleTargetLevelEMPLOYEETYPE:
		if id, ok := lk.types[codeKey(target)]; ok {
			return id, ""
		}
	case contract.ScheduleTargetLevelEMPLOYEE:
		e, ok := lk.employees[codeKey(target)]
		switch {
		case !ok:
		case e.CompanyID == companyID:
			return e.ID, ""
		case lk.scope.Allows(e.CompanyID):
			return "", issueTargetCompanyOther
		}
	case contract.ScheduleTargetLevelDIVISION:
		return one(lk.divisions[nameKey(target)])
	case contract.ScheduleTargetLevelPOSITION:
		return one(lk.positions[nameKey(target)])
	default:
		return "", ""
	}
	return "", issueTargetNotFound
}

// compareAssignmentRows runs the checks that need the database state or the other rows, in file order: the begun rule
// (BR2), the overlap with an earlier row of the file (OVERLAP_IN_FILE, A15), and the overlap with a live assignment
// (OVERLAP_LIVE, BR3). A row of the file never closes an earlier row of the file. A live open-ended row that starts
// before the new start closes at the new start, so the next row of the same target sees the closed period; the
// preview and the job then agree. It reads the zones and the live periods in batches. It answers the accepted rows
// and the number of live rows that execute closes.
func (s *Service) compareAssignmentRows(ctx context.Context, q *store.Queries, rows []*resolvedAssignmentRow, issues *csvimport.Issues) ([]*resolvedAssignmentRow, int, error) {
	if len(rows) == 0 {
		return nil, 0, nil
	}
	var companyIDs, targetKeys []string
	for _, r := range rows {
		companyIDs = appendKey(companyIDs, r.item.CompanyID)
		targetKeys = appendKey(targetKeys, r.item.targetKey())
	}
	today := make(map[string]time.Time, len(companyIDs))
	for _, id := range companyIDs {
		day, err := s.latestToday(ctx, q, id)
		if err != nil {
			return nil, 0, err
		}
		today[id] = day
	}
	liveRows, err := q.ImportLiveAssignments(ctx, store.ImportLiveAssignmentsParams{CompanyIds: companyIDs, TargetKeys: targetKeys})
	if err != nil {
		return nil, 0, fmt.Errorf("read live assignments: %w", err)
	}
	live := map[[2]string][]livePeriod{}
	for _, l := range liveRows {
		p := livePeriod{From: l.ValidFrom.Time}
		if l.ValidUntil.Valid {
			u := l.ValidUntil.Time
			p.Until = &u
		}
		key := [2]string{l.CompanyID, l.TargetKey.String}
		live[key] = append(live[key], p)
	}

	placed := map[[2]string][]livePeriod{}
	var accepted []*resolvedAssignmentRow
	closeCount := 0
	for _, r := range rows {
		key := [2]string{r.item.CompanyID, r.item.targetKey()}
		fail := func(code string) {
			issues.Add(csvimport.Issue{Row: r.row.Number, Column: colValidFrom, Code: code, Severity: csvimport.SeverityError})
		}
		if hasBegun(r.from, today[r.item.CompanyID]) {
			fail(issueDateBegun)
			continue
		}
		if slices.ContainsFunc(placed[key], func(p livePeriod) bool { return p.overlaps(r.from, r.until) }) {
			fail(issueOverlapInFile)
			continue
		}
		verdict, at := clashWithLive(live[key], r.from, r.until)
		if verdict == liveOverlaps {
			fail(issueOverlapLive)
			continue
		}
		if verdict == liveCloses {
			closedAt := r.from
			live[key][at].Until = &closedAt
			closeCount++
		}
		placed[key] = append(placed[key], livePeriod{From: r.from, Until: r.until})
		accepted = append(accepted, r)
	}
	return accepted, closeCount, nil
}

// storeAssignmentPreview builds the answer and stores the run with the payload of the valid rows. A preview with no
// valid row stores no payload; execute refuses it (BR43, AC97).
func (s *Service) storeAssignmentPreview(ctx context.Context, accountID string, table *csvimport.Table, accepted []*resolvedAssignmentRow, closeCount int, issues *csvimport.Issues) (contract.ScheduleAssignmentImportPreview, error) {
	var none contract.ScheduleAssignmentImportPreview
	sample := []contract.ImportSampleRow{}
	payload := assignmentImportPayload{ChunkRows: s.chunkRows(), Items: make([]assignmentImportItem, 0, len(accepted))}
	for _, r := range accepted {
		payload.Items = append(payload.Items, r.item)
		if len(sample) < sampleRowCount {
			cells := make(map[string]string, len(table.Headers))
			for i, h := range table.Headers {
				cells[h] = r.row.cells[i]
			}
			sample = append(sample, contract.ImportSampleRow{RowNumber: r.row.Number, Cells: cells})
		}
	}

	runID := importrun.NewID()
	expires := s.now().Add(importrun.PreviewTTL)
	body := contract.ScheduleAssignmentImportPreview{
		ImportId: runID, TotalRows: len(table.Rows), ValidRows: len(accepted), ErrorRows: issues.ErrorRows(),
		WarningRows: issues.WarningRows(), CloseCount: closeCount, Issues: importIssuesBody(issues), IssuesTotal: issues.Total(),
		Headers: table.Headers, SampleRows: sample, ExpiresAt: jsontime.Time(expires),
	}
	previewJSON, err := json.Marshal(body)
	if err != nil {
		return none, err
	}
	var payloadJSON json.RawMessage
	if len(accepted) > 0 {
		if payloadJSON, err = json.Marshal(payload); err != nil {
			return none, err
		}
	}
	if _, err := importrun.NewStore(s.pool).WithClock(s.now).Create(ctx, s.pool, importrun.CreateParams{
		ID:        runID,
		Scope:     importrun.Scope{Module: importModule, ImportType: assignmentImportType, OwnerAccountID: accountID},
		TotalRows: len(accepted), ChunkTotal: len(importrun.FixedSpans(len(accepted), payload.ChunkRows)),
		Preview: previewJSON, Payload: payloadJSON,
	}); err != nil {
		return none, err
	}
	return body, nil
}

// importIssuesBody turns the platform issue list into the wire form. It never holds cell text (platform BR26).
func importIssuesBody(is *csvimport.Issues) []contract.ImportRowIssue {
	items := is.Items()
	out := make([]contract.ImportRowIssue, 0, len(items))
	for _, it := range items {
		wire := contract.ImportRowIssue{Code: it.Code, RowNumber: it.Row, Severity: contract.ImportIssueSeverity(it.Severity)}
		if it.Column != "" {
			col := it.Column
			wire.Column = &col
		}
		if len(it.Params) > 0 {
			params := it.Params
			wire.Params = &params
		}
		out = append(out, wire)
	}
	return out
}
