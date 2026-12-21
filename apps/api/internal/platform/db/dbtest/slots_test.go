package dbtest_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	slotConst = regexp.MustCompile(`(?m)^const redisSlot = (\d+)`)
	slotCall  = regexp.MustCompile(`dbtest\.Redis\(t, (\d+|redisSlot)\)`)
)

// TestRedisSlotsAreNotShared reads every _test.go file under internal/ and checks that no two
// packages use the same Redis slot (two packages run in parallel and would flush each other's keys),
// and that every slot in use is named in the list of dbtest.go.
func TestRedisSlotsAreNotShared(t *testing.T) {
	root := filepath.Join("..", "..", "..") // internal/
	owner := map[int]string{}
	sources := map[string][]string{} // package directory → file contents
	consts := map[string]int{}       // package directory → value of `const redisSlot`
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // the repo's own test files
		if err != nil {
			return err
		}
		pkg := filepath.Dir(path)
		sources[pkg] = append(sources[pkg], string(raw))
		if m := slotConst.FindStringSubmatch(string(raw)); m != nil {
			consts[pkg], _ = strconv.Atoi(m[1])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for pkg, files := range sources {
		for _, src := range files {
			for _, m := range slotCall.FindAllStringSubmatch(src, -1) {
				slot := consts[pkg]
				if m[1] != "redisSlot" {
					slot, _ = strconv.Atoi(m[1])
				}
				if prev, ok := owner[slot]; ok && prev != pkg {
					t.Errorf("Redis slot %d is used by %s and by %s", slot, prev, pkg)
				}
				owner[slot] = pkg
			}
		}
	}

	listed := listedSlots(t)
	for slot, pkg := range owner {
		if !listed[slot] {
			t.Errorf("Redis slot %d (%s) is not in the list of dbtest.go", slot, pkg)
		}
	}
}

// listedSlots reads the slot numbers of the "Redis slots in use" comment of dbtest.go.
func listedSlots(t *testing.T) map[int]bool {
	t.Helper()
	raw, err := os.ReadFile("dbtest.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[int]bool{}
	in := false
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, "Redis slots in use") {
			in = true
			continue
		}
		if !in {
			continue
		}
		if !strings.HasPrefix(line, "//\t") {
			if len(out) > 0 {
				break
			}
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "//\t"))
		for _, f := range fields {
			f = strings.TrimSuffix(f, ",")
			if n, err := strconv.Atoi(f); err == nil {
				out[n] = true
				continue
			}
			break
		}
	}
	return out
}
