// Package settings holds the catalog types, the typed key, and the reader of the Settings module
// (ADR 0036 §1 to §4). It is module-free: a feature module reads a business parameter through the
// Reader and never imports modules/settings.
//
// A feature module declares each parameter as a Parameter value with a Key made by NewKey. The app
// collects those values in a Registry, and the catalog sync of cmd/migrate writes them to the
// database (BR2). The Reader resolves one key for a subject on a business date and returns the
// value with the id of the version that it used, or ErrNoValue (BR5 to BR7). It never returns a
// value from code.
package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// keyPattern is the CHECK of settings_parameters.key (data.md). Processes and templates use it too.
var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$`)

// Key names one parameter of the catalog. Only NewKey makes a usable Key, so the Reader never
// takes a plain string (ADR 0036 §3). The archtest checks that every key literal is declared (BR35).
type Key struct{ name string }

// NewKey returns the key with the given name. It panics when the name breaks the catalog format:
// a bad literal is a coding error and must stop the process at start-up. The argument must be a
// string literal, so the archtest can read it.
func NewKey(name string) Key {
	if !keyPattern.MatchString(name) {
		panic(fmt.Sprintf("settings: key %q must match %s", name, keyPattern))
	}
	return Key{name: name}
}

// String returns the name of the key, as stored in settings_parameters.key.
func (k Key) String() string { return k.name }

// ScopeLevel is a level of the resolution order (enum settings_scope_level).
type ScopeLevel string

// The scope levels. LevelEmployee is listed but no version can use it until the Employee record module.
const (
	LevelGlobal       ScopeLevel = "global"
	LevelCompany      ScopeLevel = "company"
	LevelLocation     ScopeLevel = "location"
	LevelDivision     ScopeLevel = "division"
	LevelPosition     ScopeLevel = "position"
	LevelEmployeeType ScopeLevel = "employee_type"
	// LevelLeaveType is the level "Jenis Cuti/Izin" (time off). It sits after employee_type and before employee.
	LevelLeaveType ScopeLevel = "leave_type"
	LevelEmployee  ScopeLevel = "employee"
)

var scopeLevels = []ScopeLevel{LevelGlobal, LevelCompany, LevelLocation, LevelDivision, LevelPosition, LevelEmployeeType, LevelLeaveType, LevelEmployee}

// ValueType is the type of a parameter value (enum settings_value_type).
type ValueType string

// The value types.
const (
	ValueInteger ValueType = "integer"
	ValueDecimal ValueType = "decimal"
	ValueBoolean ValueType = "boolean"
	ValueText    ValueType = "text"
	ValueEnum    ValueType = "enum"
	ValueObject  ValueType = "object"
)

var valueTypes = []ValueType{ValueInteger, ValueDecimal, ValueBoolean, ValueText, ValueEnum, ValueObject}

// Parameter is one catalog entry (BR1). Its columns follow settings_parameters.
type Parameter struct {
	Key         Key
	OwnerModule string
	Name        string
	Description string
	ValueType   ValueType
	Unit        string
	// ValueSchema is the JSON Schema that every stored value must satisfy.
	ValueSchema json.RawMessage
	// Limits holds the bounds that the screens show; an empty value means none.
	Limits json.RawMessage
	// Sensitive makes every change go through an approval workflow (BR14).
	Sensitive   bool
	ScopeLevels []ScopeLevel
	// FirstValue is optional. The catalog sync writes it once as a global version from the sync day,
	// when the key has no version. A sensitive key cannot have one: its change needs approval (BR14).
	FirstValue json.RawMessage
	// Check is optional. It holds a rule that JSON Schema cannot state (for example an IANA zone name).
	// It must be pure: no database, no clock. The catalog runs it on FirstValue, and the Settings
	// module runs it on each new version after the value schema passed. A nil Check adds no rule.
	Check func(value json.RawMessage) error
}

// TemplateKind is the kind of a template (enum template_kind).
type TemplateKind string

// TemplateNotification is the only kind in this job.
const TemplateNotification TemplateKind = "notification"

// FirstStep is one step of the first workflow version that the catalog sync seeds (workflow_steps).
// Its position in Process.FirstSteps gives its step order, from 1.
type FirstStep struct {
	ApproverPermission   string
	EscalationPermission string
	TimeLimitHours       int32
}

// Process is a workflow process that the catalog seeds (workflow_processes). FirstSteps is the first
// workflow version for all companies. The sync writes it once, when the process has no version; an
// administrator then changes it through a pending change (flow.md → Catalog sync).
//
// AllowsAtasan lets a version of the process hold an `ATASAN` step (settings/delta-time-off.md §1).
// A process with AllowsAtasan may have no FirstSteps: the sync then writes the process row and no
// version, and the command `migrate seed-atasan` writes the first version later (plan N5, T89).
type Process struct {
	Key                 string
	Name                string
	ApproverPermissions []string
	Conditions          []string
	AllowsAtasan        bool
	FirstSteps          []FirstStep
}

// Template is a template key that the catalog seeds (templates). FirstTitle and FirstBody are the first
// version, written once when the template has no version.
type Template struct {
	Key                 string
	Name                string
	Kind                TemplateKind
	AllowedPlaceholders []string
	FirstTitle          string
	FirstBody           string
}

// Registry collects the catalog entries of every module. internal/app builds it at start-up and
// passes it to the catalog sync. It is not safe for concurrent writes; fill it before use.
type Registry struct {
	parameters map[string]Parameter
	processes  map[string]Process
	templates  map[string]Template
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		parameters: map[string]Parameter{},
		processes:  map[string]Process{},
		templates:  map[string]Template{},
	}
}

// AddParameter adds an entry. It refuses a zero key, a duplicate key, an unknown value type or
// scope level, no scope level, no value schema, a first value on a sensitive key, and a first value
// that breaks the value schema.
func (r *Registry) AddParameter(p Parameter) error {
	name := p.Key.String()
	switch {
	case name == "":
		return fmt.Errorf("settings: parameter has no key")
	case r.has(name):
		return fmt.Errorf("settings: key %q is declared twice", name)
	case !slices.Contains(valueTypes, p.ValueType):
		return fmt.Errorf("settings: key %q has unknown value type %q", name, p.ValueType)
	case len(p.ScopeLevels) == 0:
		return fmt.Errorf("settings: key %q has no scope level", name)
	case len(p.ValueSchema) == 0:
		return fmt.Errorf("settings: key %q has no value schema", name)
	}
	for _, l := range p.ScopeLevels {
		if !slices.Contains(scopeLevels, l) {
			return fmt.Errorf("settings: key %q has unknown scope level %q", name, l)
		}
	}
	if len(p.FirstValue) > 0 {
		if p.Sensitive {
			return fmt.Errorf("settings: key %q is sensitive and cannot have a first value", name)
		}
		if err := checkFirstValue(name, p.ValueSchema, p.FirstValue); err != nil {
			return err
		}
		if p.Check != nil {
			if err := p.Check(p.FirstValue); err != nil {
				return fmt.Errorf("settings: the first value of key %q fails its check: %w", name, err)
			}
		}
	}
	r.parameters[name] = p
	return nil
}

// CheckFor returns the Check hook of the key. It returns nil for a nil registry, an unknown key, or a
// key without a hook, so a caller runs the hook only when it is not nil.
func (r *Registry) CheckFor(key string) func(value json.RawMessage) error {
	if r == nil {
		return nil
	}
	return r.parameters[key].Check
}

// checkFirstValue refuses a first value that is not JSON or that breaks the value schema.
func checkFirstValue(name string, schema, value json.RawMessage) error {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return fmt.Errorf("settings: key %q has a value schema that is not valid JSON: %w", name, err)
	}
	const resource = "urn:catalog:first-value-schema"
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(resource, doc); err != nil {
		return fmt.Errorf("settings: key %q has a value schema that is refused: %w", name, err)
	}
	compiled, err := compiler.Compile(resource)
	if err != nil {
		return fmt.Errorf("settings: key %q has a value schema that does not compile: %w", name, err)
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(value))
	if err != nil {
		return fmt.Errorf("settings: key %q has a first value that is not valid JSON: %w", name, err)
	}
	if err := compiled.Validate(instance); err != nil {
		return fmt.Errorf("settings: the first value of key %q breaks its value schema: %w", name, err)
	}
	return nil
}

// The limits of the tables that the first versions fill (data.md): 1 to 10 steps, 1 to 720 hours,
// a title of 1 to 200 characters, and a body of 1 to 2000 characters.
const (
	maxSteps         = 10
	maxTimeLimitHour = 720
	maxTitleLength   = 200
	maxBodyLength    = 2000
)

// AddProcess adds a workflow process. It refuses a bad or duplicate key and a first version that the
// tables would refuse. Only a process with AllowsAtasan may have no first step.
func (r *Registry) AddProcess(p Process) error {
	if !keyPattern.MatchString(p.Key) {
		return fmt.Errorf("settings: process key %q must match %s", p.Key, keyPattern)
	}
	if _, ok := r.processes[p.Key]; ok {
		return fmt.Errorf("settings: process %q is declared twice", p.Key)
	}
	if len(p.FirstSteps) > maxSteps {
		return fmt.Errorf("settings: process %q has %d first steps, at most %d are allowed", p.Key, len(p.FirstSteps), maxSteps)
	}
	if len(p.FirstSteps) == 0 && !p.AllowsAtasan {
		return fmt.Errorf("settings: process %q needs 1 to %d first steps, got 0", p.Key, maxSteps)
	}
	for i, s := range p.FirstSteps {
		if s.ApproverPermission == "" || s.EscalationPermission == "" || s.TimeLimitHours < 1 || s.TimeLimitHours > maxTimeLimitHour {
			return fmt.Errorf("settings: process %q first step %d needs both permissions and a time limit of 1 to %d hours", p.Key, i+1, maxTimeLimitHour)
		}
	}
	r.processes[p.Key] = p
	return nil
}

// AddTemplate adds a template key. It refuses a bad or duplicate key, an unknown kind, and a first
// version that the table would refuse.
func (r *Registry) AddTemplate(t Template) error {
	if !keyPattern.MatchString(t.Key) {
		return fmt.Errorf("settings: template key %q must match %s", t.Key, keyPattern)
	}
	if t.Kind != TemplateNotification {
		return fmt.Errorf("settings: template %q has unknown kind %q", t.Key, t.Kind)
	}
	if n := utf8.RuneCountInString(t.FirstTitle); n < 1 || n > maxTitleLength {
		return fmt.Errorf("settings: template %q first title must have 1 to %d characters", t.Key, maxTitleLength)
	}
	if n := utf8.RuneCountInString(t.FirstBody); n < 1 || n > maxBodyLength {
		return fmt.Errorf("settings: template %q first body must have 1 to %d characters", t.Key, maxBodyLength)
	}
	if _, ok := r.templates[t.Key]; ok {
		return fmt.Errorf("settings: template %q is declared twice", t.Key)
	}
	r.templates[t.Key] = t
	return nil
}

func (r *Registry) has(name string) bool {
	_, ok := r.parameters[name]
	return ok
}

// Parameters returns the entries in key order.
func (r *Registry) Parameters() []Parameter { return sortedValues(r.parameters) }

// Processes returns the processes in key order.
func (r *Registry) Processes() []Process { return sortedValues(r.processes) }

// Templates returns the templates in key order.
func (r *Registry) Templates() []Template { return sortedValues(r.templates) }

func sortedValues[T any](m map[string]T) []T {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]T, len(keys))
	for i, k := range keys {
		out[i] = m[k]
	}
	return out
}
