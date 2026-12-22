package dbtest_test

import (
	"fmt"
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

// TestMaxRedisSlotMatchesDocs checks that `maxRedisSlot`, the "0 to N" text of the slot list, and
// the Redis doc comment name the same limit, that no listed slot is above that limit, and that
// base 32 plus the limit stays below the 64 indexes of the test Redis. It does not require every
// slot up to the limit to be listed: free slots are expected. TestRedisSlotsAreNotShared checks
// that every slot in use is listed.
func TestMaxRedisSlotMatchesDocs(t *testing.T) {
	raw, err := os.ReadFile("dbtest.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	m := regexp.MustCompile(`(?m)^const maxRedisSlot = (\d+)`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("const maxRedisSlot not found in dbtest.go")
	}
	maxSlot, _ := strconv.Atoi(m[1])
	for _, text := range []string{
		fmt.Sprintf("one slot per package, 0 to %d)", maxSlot),
		fmt.Sprintf("(slot 0 to %d)", maxSlot),
		fmt.Sprintf("the highest slot, %d,", maxSlot),
	} {
		if !strings.Contains(src, text) {
			t.Errorf("dbtest.go does not contain %q: update the comments to match maxRedisSlot = %d", text, maxSlot)
		}
	}
	for slot := range listedSlots(t) {
		if slot > maxSlot {
			t.Errorf("listed slot %d is above maxRedisSlot %d", slot, maxSlot)
		}
	}
	// The one list of documented bases. This test checks the list against the "Documented bases"
	// sentence of dbtest.go and against the 64-index limit. It does not read the docs: review keeps
	// the lists of AGENTS.md, worktree-env.md, and docs/ai-development-flow.md equal to this one.
	const redisDatabases = 64
	documentedBases := []int{1, 2, 32}
	names := make([]string, len(documentedBases))
	for i, base := range documentedBases {
		names[i] = strconv.Itoa(base)
		if base < 1 || base+maxSlot >= redisDatabases {
			t.Errorf("base %d plus maxRedisSlot %d reaches index %d; the test Redis has %d indexes (base must be 1 or more)",
				base, maxSlot, base+maxSlot, redisDatabases)
		}
	}
	if want := "Documented bases: " + strings.Join(names, ", ") + "."; !strings.Contains(src, want) {
		t.Errorf("dbtest.go does not contain %q: update the comment to match the list of bases", want)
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
