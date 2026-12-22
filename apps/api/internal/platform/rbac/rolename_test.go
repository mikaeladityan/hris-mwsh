package rbac_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func TestRoleDisplayName(t *testing.T) {
	if got := rbac.RoleDisplayName("Keuangan", "Kepala"); got != "Keuangan · Kepala" {
		t.Errorf("roleDisplayName = %q", got)
	}
}
