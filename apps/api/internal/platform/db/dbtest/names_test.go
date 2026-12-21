package dbtest_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var runCall = regexp.MustCompile(`dbtest\.Run\(m, "([a-z][a-z0-9]*)"\)`)

// TestDatabaseCloneNamesAreNotShared checks that no two test packages pass the same name to Run.
// Run clones the template into `<template>_<name>` and drops the clone at exit. Packages run in
// parallel, so two packages with one name drop each other's database mid-run.
func TestDatabaseCloneNamesAreNotShared(t *testing.T) {
	root := filepath.Join("..", "..", "..") // internal/
	owner := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // the repo's own test files
		if err != nil {
			return err
		}
		for _, m := range runCall.FindAllStringSubmatch(string(raw), -1) {
			pkg := filepath.Dir(path)
			if prev, ok := owner[m[1]]; ok && prev != pkg {
				t.Errorf("clone name %q is used by %s and by %s", m[1], prev, pkg)
			}
			owner[m[1]] = pkg
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(owner) < 5 {
		t.Fatalf("found only %d clone names: the scan is broken", len(owner))
	}
}
