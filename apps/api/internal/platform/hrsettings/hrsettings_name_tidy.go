package hrsettings

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// KeyNameTidyRules is {"fixed_words": [...], "short_capitals_max_letters": n}: the rules of the name tidy-up
// function (employee BR71).
var KeyNameTidyRules = settings.NewKey("name_tidy.rules")

// maxShortCapitalsLetters is the top of the schema range of short_capitals_max_letters. The loader checks it
// again, so a stored value outside the range is an error and never a silent default (BR79).
const maxShortCapitalsLetters = 10

// registerNameTidy adds the parameter name_tidy.rules (employee data.md → Name tidy-up). The schema has one
// definition of "a word with no separator": the pattern refuses ASCII white space, every Unicode separator
// (\p{Z}), and every control or format character (\p{C}), so the tidy function never splits a stored word.
func registerNameTidy(reg *settings.Registry) error {
	return reg.AddParameter(settings.Parameter{
		Key:         KeyNameTidyRules,
		OwnerModule: "settings",
		Name:        "Aturan perapian nama",
		Description: "Kata yang ditulis persis seperti daftar dan batas huruf kapital pendek saat nama disimpan.",
		ValueType:   settings.ValueObject,
		ValueSchema: json.RawMessage(`{"type":"object","required":["fixed_words","short_capitals_max_letters"],"additionalProperties":false,` +
			`"properties":{"fixed_words":{"type":"array","maxItems":200,"uniqueItems":true,` +
			`"items":{"type":"string","minLength":1,"maxLength":30,"pattern":"^[^\\s\\p{Z}\\p{C}]+$"}},` +
			`"short_capitals_max_letters":{"type":"integer","minimum":0,"maximum":10}}}`),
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
	var value struct {
		FixedWords              *[]string `json:"fixed_words"`
		ShortCapitalsMaxLetters *int      `json:"short_capitals_max_letters"`
	}
	if err := json.Unmarshal(got.Value, &value); err != nil {
		return nametidy.Rules{}, fmt.Errorf("hrsettings: read %s: %w", KeyNameTidyRules, err)
	}
	if value.FixedWords == nil || value.ShortCapitalsMaxLetters == nil {
		return nametidy.Rules{}, fmt.Errorf("hrsettings: read %s: a field is missing", KeyNameTidyRules)
	}
	if n := *value.ShortCapitalsMaxLetters; n < 0 || n > maxShortCapitalsLetters {
		return nametidy.Rules{}, fmt.Errorf("hrsettings: read %s: short_capitals_max_letters %d is out of range", KeyNameTidyRules, n)
	}
	return nametidy.NewRules(*value.FixedWords, *value.ShortCapitalsMaxLetters), nil
}
