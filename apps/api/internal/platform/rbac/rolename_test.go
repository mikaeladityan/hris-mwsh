package rbac_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func TestRoleDisplayName(t *testing.T) {
	if got := rbac.RoleDisplayName("Gudang", "Kepala"); got != "Gudang · Kepala" {
		t.Errorf("roleDisplayName = %q", got)
	}
}
