package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan"
	settingsmod "github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	settingsstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// NewCatalog collects the catalog entries of every module (ADR 0036 §2). A feature module adds its
// RegisterCatalog call here. cmd/migrate passes the result to SyncCatalog. The registry holds no
// invariant of issue #11 (BR36).
func NewCatalog() (*platformsettings.Registry, error) {
	reg := platformsettings.NewRegistry()
	if err := settingsmod.RegisterCatalog(reg); err != nil {
		return nil, fmt.Errorf("catalog: settings module: %w", err)
	}
	if err := me.RegisterCatalog(reg); err != nil {
		return nil, fmt.Errorf("catalog: me module: %w", err)
	}
	if err := hrsettings.RegisterCatalog(reg); err != nil {
		return nil, fmt.Errorf("catalog: hrsettings (hr-core, calendar, and privacy-notice entries): %w", err)
	}
	if err := announcement.RegisterCatalog(reg); err != nil {
		return nil, fmt.Errorf("catalog: announcement module: %w", err)
	}
	if err := plannedwork.RegisterCatalog(reg); err != nil {
		return nil, fmt.Errorf("catalog: schedule parameters: %w", err)
	}
	if err := authsettings.RegisterCatalog(reg); err != nil {
		return nil, fmt.Errorf("catalog: session parameters: %w", err)
	}
	if err := permohonan.RegisterCatalog(reg); err != nil {
		return nil, fmt.Errorf("catalog: permohonan module: %w", err)
	}
	if err := overtime.RegisterCatalog(reg); err != nil {
		return nil, fmt.Errorf("catalog: overtime module: %w", err)
	}
	return reg, nil
}

// SyncCounts counts the entries of one kind that a sync inserted, updated, or removed.
type SyncCounts struct{ Inserted, Updated, Removed int }

func (c SyncCounts) changed() bool { return c.Inserted+c.Updated+c.Removed > 0 }

// SyncResult is what one catalog sync did.
type SyncResult struct {
	Parameters, Processes, Templates SyncCounts
	// SeededWorkflowVersions, SeededTemplateVersions, and SeededParameterVersions count the first
	// versions that the sync wrote.
	SeededWorkflowVersions, SeededTemplateVersions, SeededParameterVersions int
}

// Changed reports whether the sync wrote anything. A second run on an unchanged registry reports false.
func (r SyncResult) Changed() bool {
	return r.Parameters.changed() || r.Processes.changed() || r.Templates.changed() ||
		r.SeededWorkflowVersions > 0 || r.SeededTemplateVersions > 0 || r.SeededParameterVersions > 0
}

// String is the line that cmd/migrate prints.
func (r SyncResult) String() string {
	return fmt.Sprintf("catalog: parameters +%d ~%d -%d, processes +%d ~%d -%d, templates +%d ~%d -%d, seeded %d workflow, %d template, and %d parameter versions",
		r.Parameters.Inserted, r.Parameters.Updated, r.Parameters.Removed,
		r.Processes.Inserted, r.Processes.Updated, r.Processes.Removed,
		r.Templates.Inserted, r.Templates.Updated, r.Templates.Removed,
		r.SeededWorkflowVersions, r.SeededTemplateVersions, r.SeededParameterVersions)
}

// SyncCatalog writes the registry to the database in one transaction (ADR 0036 §2, BR2). It inserts
// new entries, updates changed ones, and removes an entry that the registry no longer holds when
// nothing refers to it. It fails, and writes nothing, when a changed schema refuses a stored version
// or when an entry with versions or changes is missing from the registry. It seeds the first workflow
// version and the first template version of a new key once, starting on today (N4).
// A second run on an unchanged registry writes nothing.
func SyncCatalog(ctx context.Context, pool *pgxpool.Pool, reg *platformsettings.Registry, today time.Time) (SyncResult, error) {
	var result SyncResult
	day := pgtype.Date{Time: time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockCatalogSync(ctx); err != nil {
			return fmt.Errorf("catalog: lock: %w", err)
		}
		var err error
		if result.Parameters, result.SeededParameterVersions, err = syncParameters(ctx, tx, q, reg.Parameters(), day); err != nil {
			return err
		}
		if result.Processes, result.SeededWorkflowVersions, err = syncProcesses(ctx, q, reg.Processes(), day); err != nil {
			return err
		}
		result.Templates, result.SeededTemplateVersions, err = syncTemplates(ctx, q, reg.Templates(), day)
		return err
	})
	if err != nil {
		return SyncResult{}, err
	}
	return result, nil
}

func syncParameters(ctx context.Context, tx pgx.Tx, q *store.Queries, want []platformsettings.Parameter, day pgtype.Date) (SyncCounts, int, error) {
	var counts SyncCounts
	seeded := 0
	stored, err := q.ListCatalogParameters(ctx)
	if err != nil {
		return counts, seeded, fmt.Errorf("catalog: list parameters: %w", err)
	}
	byKey := make(map[string]store.ListCatalogParametersRow, len(stored))
	for _, row := range stored {
		byKey[row.Key] = row
	}

	for _, p := range want {
		key := p.Key.String()
		args := parameterArgs(p)
		row, exists := byKey[key]
		delete(byKey, key)
		if !exists || !parameterUnchanged(row, args) {
			if exists && !jsonEqual(row.ValueSchema, args.ValueSchema) {
				if err := checkStoredVersions(ctx, q, key, args.ValueSchema); err != nil {
					return counts, seeded, err
				}
			} else if _, err := compileSchema(key, args.ValueSchema); err != nil {
				return counts, seeded, err
			}
			if err := q.UpsertCatalogParameter(ctx, args); err != nil {
				return counts, seeded, fmt.Errorf("catalog: upsert parameter %q: %w", key, err)
			}
			if exists {
				counts.Updated++
			} else {
				counts.Inserted++
			}
		}
		ok, err := seedFirstValue(ctx, tx, q, p, day)
		if err != nil {
			return counts, seeded, err
		}
		if ok {
			seeded++
		}
	}

	for _, row := range stored {
		if _, left := byKey[row.Key]; !left {
			continue
		}
		if err := removeEntry(ctx, q, store.SettingsTargetTypeParameter, row.Key); err != nil {
			return counts, seeded, err
		}
		if err := q.DeleteCatalogParameter(ctx, row.Key); err != nil {
			return counts, seeded, fmt.Errorf("catalog: remove parameter %q: %w", row.Key, err)
		}
		counts.Removed++
	}
	return counts, seeded, nil
}

// seedFirstValue writes the first value of a parameter as a global version from the sync day. It
// writes nothing when the entry has no first value or when any version or change already holds the
// key, a cancelled version included: the seed runs once, like the first versions of a process (A12).
func seedFirstValue(ctx context.Context, tx pgx.Tx, q *store.Queries, p platformsettings.Parameter, day pgtype.Date) (bool, error) {
	if len(p.FirstValue) == 0 {
		return false, nil
	}
	key := p.Key.String()
	held, err := q.CountCatalogRowsHeld(ctx, store.CountCatalogRowsHeldParams{TargetType: store.SettingsTargetTypeParameter, TargetKey: key})
	if err != nil {
		return false, fmt.Errorf("catalog: count rows of parameter %q: %w", key, err)
	}
	if held > 0 {
		return false, nil
	}
	_, err = settingsstore.New(tx).InsertParameterVersion(ctx, settingsstore.InsertParameterVersionParams{
		ParameterKey: key, ScopeLevel: settingsstore.SettingsScopeLevelGlobal, Value: []byte(p.FirstValue), EffectiveFrom: day,
	})
	if err != nil {
		return false, fmt.Errorf("catalog: seed the first value of parameter %q: %w", key, err)
	}
	return true, nil
}

func parameterArgs(p platformsettings.Parameter) store.UpsertCatalogParameterParams {
	limits := []byte(p.Limits)
	if len(limits) == 0 {
		limits = []byte(`{}`)
	}
	levels := make([]string, len(p.ScopeLevels))
	for i, l := range p.ScopeLevels {
		levels[i] = string(l)
	}
	return store.UpsertCatalogParameterParams{
		Key: p.Key.String(), OwnerModule: p.OwnerModule, Name: p.Name,
		Description: optionalText(p.Description), ValueType: store.SettingsValueType(p.ValueType), Unit: optionalText(p.Unit),
		ValueSchema: []byte(p.ValueSchema), Limits: limits, Sensitive: p.Sensitive, ScopeLevels: levels,
	}
}

func parameterUnchanged(row store.ListCatalogParametersRow, want store.UpsertCatalogParameterParams) bool {
	return row.OwnerModule == want.OwnerModule && row.Name == want.Name &&
		row.Description == want.Description && row.ValueType == want.ValueType && row.Unit == want.Unit &&
		row.Sensitive == want.Sensitive && jsonEqual(row.ValueSchema, want.ValueSchema) && jsonEqual(row.Limits, want.Limits) &&
		slices.Equal(sortedCopy(row.ScopeLevels), sortedCopy(want.ScopeLevels))
}

// checkStoredVersions fails when the new schema refuses a live version of the key (BR3).
func checkStoredVersions(ctx context.Context, q *store.Queries, key string, schema []byte) error {
	compiled, err := compileSchema(key, schema)
	if err != nil {
		return err
	}
	versions, err := q.ListSettingVersions(ctx, key)
	if err != nil {
		return fmt.Errorf("catalog: list versions of %q: %w", key, err)
	}
	for _, v := range versions {
		instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(v.Value))
		if err != nil {
			return fmt.Errorf("catalog: parameter %q version %s holds no valid JSON: %w", key, v.ID, err)
		}
		if err := compiled.Validate(instance); err != nil {
			return fmt.Errorf("catalog: the new schema of parameter %q refuses the stored version %s: %w", key, v.ID, err)
		}
	}
	return nil
}

func compileSchema(key string, schema []byte) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return nil, fmt.Errorf("catalog: the value schema of parameter %q is not valid JSON: %w", key, err)
	}
	compiler := jsonschema.NewCompiler()
	const resource = "urn:catalog:value-schema"
	if err := compiler.AddResource(resource, doc); err != nil {
		return nil, fmt.Errorf("catalog: the value schema of parameter %q is refused: %w", key, err)
	}
	compiled, err := compiler.Compile(resource)
	if err != nil {
		return nil, fmt.Errorf("catalog: the value schema of parameter %q does not compile: %w", key, err)
	}
	return compiled, nil
}

// removeEntry fails when a version or a change still refers to the key (BR2).
func removeEntry(ctx context.Context, q *store.Queries, target store.SettingsTargetType, key string) error {
	held, err := q.CountCatalogRowsHeld(ctx, store.CountCatalogRowsHeldParams{TargetType: target, TargetKey: key})
	if err != nil {
		return fmt.Errorf("catalog: count rows of %s %q: %w", target, key, err)
	}
	if held > 0 {
		return fmt.Errorf("catalog: the registry no longer declares %s %q, but %d version or change rows hold it; restore the entry", target, key, held)
	}
	return nil
}

func syncProcesses(ctx context.Context, q *store.Queries, want []platformsettings.Process, day pgtype.Date) (SyncCounts, int, error) {
	var counts SyncCounts
	seeded := 0
	stored, err := q.ListCatalogProcesses(ctx)
	if err != nil {
		return counts, seeded, fmt.Errorf("catalog: list processes: %w", err)
	}
	byKey := make(map[string]store.ListCatalogProcessesRow, len(stored))
	for _, row := range stored {
		byKey[row.Key] = row
	}

	for _, p := range want {
		args := store.UpsertCatalogProcessParams{
			Key: p.Key, Name: p.Name, ApproverPermissions: nonNil(p.ApproverPermissions), Conditions: nonNil(p.Conditions),
			AllowsAtasan: p.AllowsAtasan,
		}
		row, exists := byKey[p.Key]
		delete(byKey, p.Key)
		if !exists || row.Name != args.Name || row.AllowsAtasan != args.AllowsAtasan ||
			!slices.Equal(row.ApproverPermissions, args.ApproverPermissions) || !slices.Equal(row.Conditions, args.Conditions) {
			if err := q.UpsertCatalogProcess(ctx, args); err != nil {
				return counts, seeded, fmt.Errorf("catalog: upsert process %q: %w", p.Key, err)
			}
			if exists {
				counts.Updated++
			} else {
				counts.Inserted++
			}
		}
		// A process with no first steps gets its first version later from `migrate seed-atasan` (T89).
		if len(p.FirstSteps) == 0 || (exists && row.HasVersion) {
			continue
		}
		versionID, err := q.InsertSeedWorkflowVersion(ctx, store.InsertSeedWorkflowVersionParams{ProcessKey: p.Key, EffectiveFrom: day})
		if err != nil {
			return counts, seeded, fmt.Errorf("catalog: seed the workflow of %q: %w", p.Key, err)
		}
		for i, s := range p.FirstSteps {
			err := q.InsertSeedWorkflowStep(ctx, store.InsertSeedWorkflowStepParams{
				VersionID: versionID, StepOrder: int32(i + 1), ApproverPermission: pgtype.Text{String: s.ApproverPermission, Valid: true},
				EscalationPermission: s.EscalationPermission, TimeLimitHours: s.TimeLimitHours,
			})
			if err != nil {
				return counts, seeded, fmt.Errorf("catalog: seed step %d of %q: %w", i+1, p.Key, err)
			}
		}
		seeded++
	}

	for _, row := range stored {
		if _, left := byKey[row.Key]; !left {
			continue
		}
		if err := removeEntry(ctx, q, store.SettingsTargetTypeWorkflow, row.Key); err != nil {
			return counts, seeded, err
		}
		if err := q.DeleteCatalogProcess(ctx, row.Key); err != nil {
			return counts, seeded, fmt.Errorf("catalog: remove process %q: %w", row.Key, err)
		}
		counts.Removed++
	}
	return counts, seeded, nil
}

func syncTemplates(ctx context.Context, q *store.Queries, want []platformsettings.Template, day pgtype.Date) (SyncCounts, int, error) {
	var counts SyncCounts
	seeded := 0
	stored, err := q.ListCatalogTemplates(ctx)
	if err != nil {
		return counts, seeded, fmt.Errorf("catalog: list templates: %w", err)
	}
	byKey := make(map[string]store.ListCatalogTemplatesRow, len(stored))
	for _, row := range stored {
		byKey[row.Key] = row
	}

	for _, t := range want {
		args := store.UpsertCatalogTemplateParams{
			Key: t.Key, Name: t.Name, Kind: store.TemplateKind(t.Kind), AllowedPlaceholders: nonNil(t.AllowedPlaceholders),
		}
		row, exists := byKey[t.Key]
		delete(byKey, t.Key)
		if !exists || row.Name != args.Name || row.Kind != args.Kind || !slices.Equal(row.AllowedPlaceholders, args.AllowedPlaceholders) {
			if err := q.UpsertCatalogTemplate(ctx, args); err != nil {
				return counts, seeded, fmt.Errorf("catalog: upsert template %q: %w", t.Key, err)
			}
			if exists {
				counts.Updated++
			} else {
				counts.Inserted++
			}
		}
		if exists && row.HasVersion {
			continue
		}
		err := q.InsertSeedTemplateVersion(ctx, store.InsertSeedTemplateVersionParams{
			TemplateKey: t.Key, Title: t.FirstTitle, Body: t.FirstBody, EffectiveFrom: day,
		})
		if err != nil {
			return counts, seeded, fmt.Errorf("catalog: seed the text of template %q: %w", t.Key, err)
		}
		seeded++
	}

	for _, row := range stored {
		if _, left := byKey[row.Key]; !left {
			continue
		}
		if err := removeEntry(ctx, q, store.SettingsTargetTypeTemplate, row.Key); err != nil {
			return counts, seeded, err
		}
		if err := q.DeleteCatalogTemplate(ctx, row.Key); err != nil {
			return counts, seeded, fmt.Errorf("catalog: remove template %q: %w", row.Key, err)
		}
		counts.Removed++
	}
	return counts, seeded, nil
}

// optionalText maps an empty string to NULL.
func optionalText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// nonNil turns a nil slice into an empty one: the columns are NOT NULL.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func sortedCopy[T ~string](s []T) []T {
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}

// jsonEqual compares two JSON documents by value: key order and spacing do not count.
func jsonEqual(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}
