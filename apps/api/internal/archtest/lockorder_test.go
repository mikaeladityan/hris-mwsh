package archtest_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
)

func lockFixture(name string) string { return filepath.Join("testdata", "lockorder", name) }

// AC122 (lock part), positive control: a path that takes RBAC_GRANT before DIVISION_TREE or POSITION_ORDER fails.
func TestRBACLockOrderFailsOnTheWrongOrder(t *testing.T) {
	vs, err := archtest.CheckRBACLockOrder(lockFixture("wrong"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 2 {
		t.Fatalf("violations = %+v, want two", vs)
	}
	for _, v := range vs {
		if v.Rule != archtest.RuleRBACLockOrder || !strings.Contains(v.To, "after RBAC_GRANT") {
			t.Fatalf("violation = %+v", v)
		}
	}
	if !strings.Contains(vs[0].To, "GrantBeforeTree takes DIVISION_TREE") || !strings.Contains(vs[1].To, "InsideLiteral takes POSITION_ORDER") {
		t.Fatalf("violations = %+v", vs)
	}
}

func TestRBACLockOrderAcceptsTheRightOrder(t *testing.T) {
	vs, err := archtest.CheckRBACLockOrder(lockFixture("right"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("violations = %+v", vs)
	}
}

func TestRBACLockOrderReportsAMissingRoot(t *testing.T) {
	if _, err := archtest.CheckRBACLockOrder(lockFixture("absent")); err == nil {
		t.Fatal("a missing root must be an error")
	}
}

// D14 and N2: the real rbac module and the shared rbacadmin package take the locks in order.
func TestRealRBACPathsTakeLocksInOrder(t *testing.T) {
	// The employee module holds the publish: steps 4.1, 4.2, then 5 (AC122).
	for _, root := range []string{"../modules/rbac", "../platform/rbacadmin", "../modules/employee"} {
		vs, err := archtest.CheckRBACLockOrder(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(vs) != 0 {
			t.Fatalf("%s: violations = %+v", root, vs)
		}
	}
}
