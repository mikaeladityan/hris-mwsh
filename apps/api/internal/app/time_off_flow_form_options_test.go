package app

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// top1-s1-F7, towire-r1-s3-F2: both form-options endpoints answer through the real handler with the types and the limits
// of leave. The post-sync seed gives ANNUAL at most 12 days per request and MATERNITY 90 (the employee is FEMALE). A
// permohonan service built without the leave TypeReader fails this test, which a direct call to the binding does not.
func TestFormOptionsThroughLeaveBindingRoutes(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	employee := w.person("Reffy", "")

	for _, tc := range []struct {
		name string
		as   *flowPerson
		path string
	}{
		{"employee", employee, "/api/app/permohonan/me/form-options"},
		{"HR", hr, "/api/app/permohonan/form-options?employee_id=" + employee.EmployeeID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := w.do(tc.as, http.MethodGet, tc.path, nil)
			flowWant(t, rec, http.StatusOK, "")
			var options contract.ResponsePermohonanFormOptions
			flowData(t, rec, &options)

			limits := map[string]int{}
			for _, o := range options.Types {
				limits[o.Code] = o.MaxDaysPerRequest
			}
			if limits["ANNUAL"] != 12 || limits["MATERNITY"] != 90 {
				t.Fatalf("max_days_per_request by code = %v, want ANNUAL 12 and MATERNITY 90 from the leave Settings values", limits)
			}
		})
	}
}
