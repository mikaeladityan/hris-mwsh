package hrsettings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// KeyNameTidyRules is {"fixed_words": [...], "short_capitals_max_letters": n}: the rules of the name tidy-up
// function (employee BR71).
var KeyNameTidyRules = settings.NewKey("name_tidy.rules")

// nameTidySchema is the value schema of the parameter, the one source of the catalog and of the loader. It has one
// definition of "a word with no separator": the pattern refuses ASCII white space, every Unicode separator (\p{Z}),
// and every control or format character (\p{C}), so the tidy function never splits a stored word.
const nameTidySchema = `{"type":"object","required":["fixed_words","short_capitals_max_letters"],"additionalProperties":false,` +
	`"properties":{"fixed_words":{"type":"array","maxItems":200,"uniqueItems":true,` +
	`"items":{"type":"string","minLength":1,"maxLength":30,"pattern":"^[^\\s\\p{Z}\\p{C}]+$"}},` +
	`"short_capitals_max_letters":{"type":"integer","minimum":0,"maximum":10}}}`

// compiledNameTidySchema compiles nameTidySchema once. The loader checks every stored value against it, so a value
// that the catalog would refuse is an error and never a silent default (BR79).
var compiledNameTidySchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(nameTidySchema))
	if err != nil {
		return nil, err
	}
	const resource = "urn:hrsettings:name-tidy-rules"
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(resource, doc); err != nil {
		return nil, err
	}
	return compiler.Compile(resource)
})

// registerNameTidy adds the parameter name_tidy.rules (employee data.md → Name tidy-up).
func registerNameTidy(reg *settings.Registry) error {
	return reg.AddParameter(settings.Parameter{
		Key:         KeyNameTidyRules,
		OwnerModule: "settings",
		Name:        "Aturan perapian nama",
		Description: "Kata yang ditulis persis seperti daftar dan batas huruf kapital pendek saat nama disimpan.",
		ValueType:   settings.ValueObject,
		ValueSchema: json.RawMessage(nameTidySchema),
		FirstValue:  json.RawMessage(`{"fixed_words":["bin","binti","van","de","al"],"short_capitals_max_letters":3}`),
		ScopeLevels: []settings.ScopeLevel{settings.LevelGlobal},
	})
}

// NameTidyRules returns the tidy rules on the business date (employee BR71). Of two words with the same match key
// it keeps the first (AC175). A missing value and an invalid value are errors: the code holds no default (BR79).
func (p *Policy) NameTidyRules(ctx context.Context, d placement.DBTX, businessDate time.Time) (nametidy.Rules, error) {
	got, err := p.reader.Resolve(ctx, d, KeyNameTidyRules, settings.Subject{}, businessDate)
	if err != nil {
		return nametidy.Rules{}, err
	}
	return rulesFromValue(got.Value)
}

// rulesFromValue checks a stored value against the catalog schema, then builds the rules. The schema type integer
// accepts 3.0, so the limit is read as a number and converted after the check.
func rulesFromValue(raw json.RawMessage) (nametidy.Rules, error) {
	schema, err := compiledNameTidySchema()
	if err != nil {
		return nametidy.Rules{}, fmt.Errorf("hrsettings: compile the schema of %s: %w", KeyNameTidyRules, err)
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nametidy.Rules{}, fmt.Errorf("hrsettings: read %s: %w", KeyNameTidyRules, err)
	}
	if err := schema.Validate(instance); err != nil {
		return nametidy.Rules{}, fmt.Errorf("hrsettings: %s breaks its schema: %w", KeyNameTidyRules, err)
	}
	var value struct {
		FixedWords              []string `json:"fixed_words"`
		ShortCapitalsMaxLetters float64  `json:"short_capitals_max_letters"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nametidy.Rules{}, fmt.Errorf("hrsettings: read %s: %w", KeyNameTidyRules, err)
	}
	return nametidy.NewRules(value.FixedWords, int(value.ShortCapitalsMaxLetters)), nil
}
