package contract_test

import (
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// The conditional rules of the time off contract (review r1 of the lock): the request validator of the API uses the
// JSON Schema 2020-12 mode, so `if`/`then` and `not` decide 422 before any handler runs. Each case names the schema,
// a body, and whether the body is valid.
func TestTimeOffSchemaRules(t *testing.T) {
	doc, err := contract.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	const id = "11111111-1111-4111-8111-111111111111"
	type body = map[string]any
	cases := []struct {
		name   string
		schema string
		body   body
		valid  bool
	}{
		// tolock-r1-r1-s2-F1: a zero adjustment is refused; half steps of both signs are accepted.
		{"leave adjustment days 0", "RequestLeaveAdjustment", body{"idempotency_key": id, "bucket": "ANNUAL", "days": 0, "reason": "0123456789"}, false},
		{"leave adjustment days 0.5", "RequestLeaveAdjustment", body{"idempotency_key": id, "bucket": "ANNUAL", "days": 0.5, "reason": "0123456789"}, true},
		{"leave adjustment days -0.5", "RequestLeaveAdjustment", body{"idempotency_key": id, "bucket": "ANNUAL", "days": -0.5, "reason": "0123456789"}, true},
		// tolock-r1-r1-s3-F1: the preview takes only `file` and `reason`.
		{"import preview with extra field", "RequestLeaveAdjustmentImportPreview", body{"file": "x", "reason": "0123456789", "units": "1"}, false},
		{"import preview", "RequestLeaveAdjustmentImportPreview", body{"file": "x", "reason": "0123456789"}, true},
		// tolock-r1-r1-s5-F1: APPROVE takes a short note; REFUSE needs 10 to 500 characters.
		{"holiday approve short note", "RequestOvertimeHolidayDecision", body{"idempotency_key": id, "decision": "APPROVE", "expected_proposal_revision": 1, "note": "Sah"}, true},
		{"holiday approve no note", "RequestOvertimeHolidayDecision", body{"idempotency_key": id, "decision": "APPROVE", "expected_proposal_revision": 1}, true},
		{"holiday refuse no note", "RequestOvertimeHolidayDecision", body{"idempotency_key": id, "decision": "REFUSE", "expected_proposal_revision": 1}, false},
		{"holiday refuse short note", "RequestOvertimeHolidayDecision", body{"idempotency_key": id, "decision": "REFUSE", "expected_proposal_revision": 1, "note": "Sah"}, false},
		{"holiday refuse note", "RequestOvertimeHolidayDecision", body{"idempotency_key": id, "decision": "REFUSE", "expected_proposal_revision": 1, "note": "alasan penolakan"}, true},
		// tolock-r1-r1-s6-F2: a form kind is one of three; CANCELLATION has its own route.
		{"preview CANCELLATION", "RequestPermohonanPreview", body{"kind": "CANCELLATION"}, false},
		{"preview on behalf CANCELLATION", "RequestPermohonanPreviewOnBehalf", body{"employee_id": id, "kind": "CANCELLATION"}, false},
		// tolock-r1-r1-s6-F3: required and refused fields per kind, in all four form bodies.
		{"preview TIME_OFF", "RequestPermohonanPreview", body{"kind": "TIME_OFF", "leave_type_id": id, "start_date": "2026-12-25"}, true},
		{"preview TIME_OFF with work_date only", "RequestPermohonanPreview", body{"kind": "TIME_OFF", "work_date": "2026-12-25"}, false},
		{"preview TIME_OFF with a DAY_CHANGE field", "RequestPermohonanPreview", body{"kind": "TIME_OFF", "leave_type_id": id, "start_date": "2026-12-25", "work_date": "2026-12-25"}, false},
		{"preview DAY_CHANGE custom hours without times", "RequestPermohonanPreview", body{"kind": "DAY_CHANGE", "work_date": "2026-12-25", "change_kind": "CUSTOM_HOURS"}, false},
		{"preview DAY_CHANGE custom hours", "RequestPermohonanPreview", body{"kind": "DAY_CHANGE", "work_date": "2026-12-25", "change_kind": "CUSTOM_HOURS", "custom_start": "08:00", "custom_end": "16:00"}, true},
		{"preview ATTENDANCE", "RequestPermohonanPreview", body{"kind": "ATTENDANCE", "work_date": "2026-12-25", "attendance_kind": "FORGOT_CLOCK_IN"}, true},
		{"preview ATTENDANCE with a TIME_OFF field", "RequestPermohonanPreview", body{"kind": "ATTENDANCE", "work_date": "2026-12-25", "attendance_kind": "FORGOT_CLOCK_IN", "start_date": "2026-12-25"}, false},
		{"preview on behalf TIME_OFF without dates", "RequestPermohonanPreviewOnBehalf", body{"employee_id": id, "kind": "TIME_OFF"}, false},
		{"create TIME_OFF with work_date only", "RequestPermohonanCreate", body{"kind": "TIME_OFF", "idempotency_key": id, "work_date": "2026-12-25"}, false},
		{"create TIME_OFF", "RequestPermohonanCreate", body{"kind": "TIME_OFF", "idempotency_key": id, "leave_type_id": id, "start_date": "2026-12-25"}, true},
		{"create on behalf DAY_CHANGE without change_kind", "RequestPermohonanCreateOnBehalf", body{"employee_id": id, "on_behalf_reason": "0123456789", "kind": "DAY_CHANGE", "idempotency_key": id, "work_date": "2026-12-25"}, false},
		{"create on behalf DAY_CHANGE", "RequestPermohonanCreateOnBehalf", body{"employee_id": id, "on_behalf_reason": "0123456789", "kind": "DAY_CHANGE", "idempotency_key": id, "work_date": "2026-12-25", "change_kind": "DAY_OFF"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ref := doc.Components.Schemas[c.schema]
			if ref == nil || ref.Value == nil {
				t.Fatalf("schema %s is missing", c.schema)
			}
			err := ref.Value.VisitJSON(c.body, openapi3.EnableJSONSchema2020(), openapi3.EnableFormatValidation())
			if (err == nil) != c.valid {
				t.Fatalf("%s: valid = %v, want %v (err: %v)", c.schema, err == nil, c.valid, err)
			}
		})
	}
}

// tolock-r1-r1-s8-F2, F3: the closed value sets of the inbox detail and the planned work source.
func TestTimeOffClosedValueSets(t *testing.T) {
	doc, err := contract.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		schema, field string
		bad           any
	}{
		{"ResponsePermohonanInboxOvertimeOrder", "day_type", "SUNDAY"},
		{"ResponsePermohonanInboxOvertimeOrder", "status", "DONE"},
		{"ResponsePermohonanInboxOvertimeOrder", "compensation", "CASH"},
		{"SchedulePlannedWork", "source", "REQEUST"},
		{"SchedulePlannedWork", "source", ""},
	} {
		prop := doc.Components.Schemas[c.schema].Value.Properties[c.field]
		if prop == nil {
			t.Fatalf("%s.%s is missing", c.schema, c.field)
		}
		if err := prop.Value.VisitJSON(c.bad, openapi3.EnableJSONSchema2020()); err == nil {
			t.Errorf("%s.%s accepted %q", c.schema, c.field, c.bad)
		}
	}
	// `source` stays nullable and accepts HR and REQUEST.
	src := doc.Components.Schemas["SchedulePlannedWork"].Value.Properties["source"]
	for _, ok := range []any{nil, "HR", "REQUEST"} {
		if err := src.Value.VisitJSON(ok, openapi3.EnableJSONSchema2020()); err != nil {
			t.Errorf("source rejected %v: %v", ok, err)
		}
	}
}
