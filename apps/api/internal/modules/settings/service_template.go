package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
)

// Limits of a template version (data.md).
const (
	maxTemplateTitle = 200
	maxTemplateBody  = 2000
)

// placeholderPattern finds each `{name}` token. A brace that does not close is plain text.
var placeholderPattern = regexp.MustCompile(`\{([^{}]*)\}`)

// templateInput is the body of a template version. The idempotency key is outside the hash.
type templateInput struct {
	Title          string `json:"title"`
	Body           string `json:"body"`
	From           string `json:"effective_from"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"-"`
}

// templateText is the text of a version inside a change payload and a history row.
type templateText struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// checkPlaceholders refuses a `{name}` that the kind does not allow (BR24, AC30). The text is plain
// text: nothing else in it is parsed, so HTML or a script is stored as it is (AB10).
func checkPlaceholders(allowed []string, field, text string) error {
	for _, m := range placeholderPattern.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(allowed, m[1]) {
			return invalid("invalid_placeholder",
				"Placeholder {"+truncateRunes(m[1], 50)+"} tidak diizinkan untuk template ini", field)
		}
	}
	return nil
}

// cleanTemplateText trims a title or a body and checks its length. A blank text is refused.
func cleanTemplateText(raw, field, label string, max int) (string, error) {
	out := strings.TrimSpace(raw)
	if out == "" {
		return "", invalid("required", label+" wajib diisi", field)
	}
	if utf8.RuneCountInString(out) > max {
		return "", invalid("too_big", fmt.Sprintf("%s maksimal %d karakter", label, max), field)
	}
	return out, nil
}

// CreateTemplateVersion submits a new template version. A template is global, so the maker needs
// `company:access:all`. The result is always a pending change (Q28, BR14, BR24).
func (s *Service) CreateTemplateVersion(ctx context.Context, key string, in templateInput) (contract.ResponseSettingsChange, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	if user.Act != nil {
		return contract.ResponseSettingsChange{}, errActAsBlocked()
	}
	q := store.New(s.pool)
	tpl, err := q.GetTemplate(ctx, key)
	if isNoRows(err) {
		return contract.ResponseSettingsChange{}, notFound("Template tidak ditemukan")
	}
	if err != nil {
		return contract.ResponseSettingsChange{}, fmt.Errorf("get template: %w", err)
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "template.create:"+key, in)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	if replay, err := req.peek(ctx, q); err != nil || replay != nil {
		if err != nil {
			return contract.ResponseSettingsChange{}, err
		}
		return s.loadChangeResponse(ctx, q, scope, user, replay.resultID)
	}
	// BR27: a template text reaches every company.
	if err := requireAllCompanies(user, "Hanya pemegang akses semua perusahaan yang dapat mengajukan template"); err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	from, err := parseDate(in.From, "effective_from")
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	title, err := cleanTemplateText(in.Title, "title", "Judul", maxTemplateTitle)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	body, err := cleanTemplateText(in.Body, "body", "Isi", maxTemplateBody)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	if err := checkPlaceholders(tpl.AllowedPlaceholders, "title", title); err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	if err := checkPlaceholders(tpl.AllowedPlaceholders, "body", body); err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	value, err := json.Marshal(templateText{Title: title, Body: body})
	if err != nil {
		return contract.ResponseSettingsChange{}, fmt.Errorf("marshal template text: %w", err)
	}
	nc := newChange{
		targetType: store.SettingsTargetTypeTemplate, targetKey: key, subject: tpl.Name, action: store.SettingsChangeActionCreate,
		scope: scopeTarget{level: store.SettingsScopeLevelGlobal}, from: from, reason: reason, payload: changePayload{Value: value},
		lockNamespace: workflowLockNamespace, lockKey: key,
		prepare: func(ctx context.Context, q *store.Queries, today time.Time) (prepared, error) {
			if !from.After(today) {
				return prepared{}, invalid("date_begun", "Tanggal mulai harus setelah "+today.Format(dateLayout), "effective_from")
			}
			old, err := q.GetEffectiveTemplateVersion(ctx, store.GetEffectiveTemplateVersionParams{TemplateKey: key, OnDate: dateArg(today)})
			if err != nil && !isNoRows(err) {
				return prepared{}, fmt.Errorf("get effective template version: %w", err)
			}
			p := prepared{impact: contract.ResponseSettingsImpact{AffectedVersions: []impactVersion{}}}
			if err == nil {
				if p.oldValue, err = json.Marshal(templateText{Title: old.Title, Body: old.Body}); err != nil {
					return prepared{}, fmt.Errorf("marshal old template text: %w", err)
				}
			}
			return p, nil
		},
	}
	return s.submit(ctx, user, scope, req, nc)
}

// applyTemplate adds the template version of an approved change and ends the open-ended version (BR24).
// The caller holds the template lock.
func (s *Service) applyTemplate(ctx context.Context, q *store.Queries, row store.ListChangesRow, payload changePayload, who historyWho) error {
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return err
	}
	from := dayOf(row.EffectiveFrom.Time)
	if !from.After(today) {
		return errDateBegun(today)
	}
	var text templateText
	if err := json.Unmarshal(payload.Value, &text); err != nil {
		return fmt.Errorf("decode template text: %w", err)
	}
	if err := q.CloseOpenTemplateVersion(ctx, store.CloseOpenTemplateVersionParams{
		TemplateKey: row.TargetKey, EffectiveFrom: dateArg(from),
	}); err != nil {
		return mapVersionWrite(fmt.Errorf("close open template version: %w", err))
	}
	id, err := q.InsertTemplateVersion(ctx, store.InsertTemplateVersionParams{
		TemplateKey: row.TargetKey, Title: text.Title, Body: text.Body, EffectiveFrom: dateArg(from),
	})
	if err != nil {
		return mapVersionWrite(fmt.Errorf("insert template version: %w", err))
	}
	return writeHistory(ctx, q, historyEntry{
		targetType: store.SettingsTargetTypeTemplate, key: row.TargetKey, action: store.SettingsChangeActionCreate, versionID: id,
		level: store.SettingsScopeLevelGlobal, scopeKey: scopeTarget{level: store.SettingsScopeLevelGlobal}.key(), label: "Semua perusahaan",
		oldValue: payload.OldValue, newValue: payload.Value, from: dateArg(from), reason: row.Reason, who: who,
	})
}

// ---- Reading templates ---------------------------------------------------------------------------------

// templateListQuery is the validated query of the template list.
type templateListQuery struct {
	Page, Take int32
	Search     *string
	Kind       *string
	Echo       contract.QueryEcho
}

func toTemplate(r store.ListTemplatesRow) contract.ResponseSettingsTemplate {
	out := contract.ResponseSettingsTemplate{
		Key: r.Key, Name: r.Name, Kind: contract.TemplateKind(r.Kind), HasPendingChange: r.HasPendingChange,
	}
	if r.CurrentVersionID != "" {
		out.CurrentVersion = &struct {
			EffectiveFrom contract.SettingsDate `json:"effective_from"`
			Id            contract.Guid         `json:"id"`
		}{EffectiveFrom: openapi_types.Date{Time: dayOf(r.CurrentFrom.Time)}, Id: r.CurrentVersionID}
	}
	return out
}

func kindArg(kind *string) store.NullTemplateKind {
	if kind == nil || *kind == "" {
		return store.NullTemplateKind{}
	}
	return store.NullTemplateKind{TemplateKind: store.TemplateKind(*kind), Valid: true}
}

// ListTemplates lists the templates with their current version.
func (s *Service) ListTemplates(ctx context.Context, in templateListQuery) (contract.ResponseSettingsTemplateList, error) {
	q := store.New(s.pool)
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return contract.ResponseSettingsTemplateList{}, err
	}
	rows, err := q.ListTemplates(ctx, store.ListTemplatesParams{
		Today: dateArg(today), Search: textArg(in.Search), Kind: kindArg(in.Kind), RowLimit: in.Take, RowOffset: offsetOf(in.Page, in.Take),
	})
	if err != nil {
		return contract.ResponseSettingsTemplateList{}, fmt.Errorf("list templates: %w", err)
	}
	total, err := q.CountTemplates(ctx, store.CountTemplatesParams{Search: textArg(in.Search), Kind: kindArg(in.Kind)})
	if err != nil {
		return contract.ResponseSettingsTemplateList{}, fmt.Errorf("count templates: %w", err)
	}
	items := make([]contract.ResponseSettingsTemplate, len(rows))
	for i, r := range rows {
		items[i] = toTemplate(r)
	}
	return contract.ResponseSettingsTemplateList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo}, nil
}

// GetTemplate returns one template with the placeholders that its kind allows (BR24).
func (s *Service) GetTemplate(ctx context.Context, key string) (contract.ResponseSettingsTemplateDetail, error) {
	q := store.New(s.pool)
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return contract.ResponseSettingsTemplateDetail{}, err
	}
	rows, err := q.ListTemplates(ctx, store.ListTemplatesParams{Today: dateArg(today), TemplateKey: text(key), RowLimit: 1})
	if err != nil {
		return contract.ResponseSettingsTemplateDetail{}, fmt.Errorf("list templates: %w", err)
	}
	if len(rows) == 0 {
		return contract.ResponseSettingsTemplateDetail{}, notFound("Template tidak ditemukan")
	}
	tpl, err := q.GetTemplate(ctx, key)
	if err != nil {
		return contract.ResponseSettingsTemplateDetail{}, fmt.Errorf("get template: %w", err)
	}
	head := toTemplate(rows[0])
	return contract.ResponseSettingsTemplateDetail{
		Key: head.Key, Name: head.Name, Kind: head.Kind, CurrentVersion: head.CurrentVersion, HasPendingChange: head.HasPendingChange,
		AllowedPlaceholders:   tpl.AllowedPlaceholders,
		EarliestEffectiveFrom: openapi_types.Date{Time: today.AddDate(0, 0, 1)},
	}, nil
}

// templateVersionQuery is the validated query of the version list.
type templateVersionQuery struct {
	Page, Take int32
	Echo       contract.QueryEcho
}

// ListTemplateVersions lists the versions of a template with their plain text.
func (s *Service) ListTemplateVersions(ctx context.Context, key string, in templateVersionQuery) (contract.ResponseSettingsTemplateVersionList, error) {
	q := store.New(s.pool)
	if _, err := q.GetTemplate(ctx, key); isNoRows(err) {
		return contract.ResponseSettingsTemplateVersionList{}, notFound("Template tidak ditemukan")
	} else if err != nil {
		return contract.ResponseSettingsTemplateVersionList{}, fmt.Errorf("get template: %w", err)
	}
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return contract.ResponseSettingsTemplateVersionList{}, err
	}
	rows, err := q.ListTemplateVersions(ctx, store.ListTemplateVersionsParams{
		Today: dateArg(today), TemplateKey: key, RowLimit: in.Take, RowOffset: offsetOf(in.Page, in.Take),
	})
	if err != nil {
		return contract.ResponseSettingsTemplateVersionList{}, fmt.Errorf("list template versions: %w", err)
	}
	total, err := q.CountTemplateVersions(ctx, key)
	if err != nil {
		return contract.ResponseSettingsTemplateVersionList{}, fmt.Errorf("count template versions: %w", err)
	}
	items := make([]contract.ResponseSettingsTemplateVersion, len(rows))
	for i, r := range rows {
		items[i] = contract.ResponseSettingsTemplateVersion{
			Id: r.ID, TemplateKey: r.TemplateKey, Title: r.Title, Body: r.Body,
			EffectiveFrom: openapi_types.Date{Time: dayOf(r.EffectiveFrom.Time)}, EffectiveTo: dateOrNil(r.EffectiveTo),
			Status: contract.SettingsVersionStatus(r.Status),
		}
		if r.MakerID != "" {
			ref := actorRef(r.MakerID, r.MakerName)
			items[i].CreatedBy = &ref
		}
	}
	return contract.ResponseSettingsTemplateVersionList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo}, nil
}
