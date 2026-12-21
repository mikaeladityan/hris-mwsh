package dbtest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

func TestCloneName(t *testing.T) {
	cases := []struct {
		name, url, pkg, want string
		wantErr              bool
	}{
		{"plain", "postgresql://u@localhost:5432/hris_gobff_be_test?schema=public", "auth", "hris_gobff_be_test_auth", false},
		{"no query", "postgresql://u:p@h/hris_test", "rbac", "hris_test_rbac", false},
		{"dev database is refused", "postgresql://u@localhost/hris_dev", "auth", "", true},
		{"unsafe package", "postgresql://u@localhost/x_test", `a"; DROP DATABASE x`, "", true},
		{"empty package", "postgresql://u@localhost/x_test", "", "", true},
		{"too long", "postgresql://u@localhost/" + strings.Repeat("a", 50) + "_test", "package_name", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := dbtest.CloneName(tc.url, tc.pkg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseEnvFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env.test")
	content := "# comment\nNODE_ENV=test\nDATABASE_URL=\"postgresql://u@h/db_test?schema=public\"\nREDIS_DB=3 \nEMPTY=\nexport X=y\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := dbtest.ParseEnvFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got["DATABASE_URL"] != "postgresql://u@h/db_test?schema=public" || got["REDIS_DB"] != "3" || got["X"] != "y" || got["EMPTY"] != "" {
		t.Fatalf("got %v", got)
	}
}
