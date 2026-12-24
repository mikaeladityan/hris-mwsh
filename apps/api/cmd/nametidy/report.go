package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy/store"
)

// reportRoot is the only directory that a report file may live in (BR81).
const reportRoot = "/tmp"

// stagedName is the name of the report file inside its private directory.
const stagedName = "report.tmp"

// beforeOpen is a test hook. It is nil in production. It runs after every preparation and path validation step and
// immediately before the report file is created, so a test can swap a validated directory for a symlink (BR81).
var beforeOpen func()

// afterBatch is a test hook. It is nil in production. It runs after each batch read, so a test can commit a change
// between two batches and check that the run keeps its snapshot (AC171).
var afterBatch func()

// beforePublish is a test hook. It is nil in production. It runs after the report is written and closed and before it
// gets its final name, so a test can put another entry at that name (BR81).
var beforePublish func()

// row is one name value of a keyset read. It has the fields of every generated scan row, so a conversion works.
type row struct {
	ID    string
	Value string
}

// reader is one generated keyset query: the rows after the key `after`, at most `size` of them (D04, D09).
type reader func(ctx context.Context, q *store.Queries, after string, size int64) ([]row, error)

func toRows[T ~struct {
	ID    string
	Value string
}](rows []T, err error) ([]row, error) {
	if err != nil {
		return nil, err
	}
	out := make([]row, len(rows))
	for i, r := range rows {
		out[i] = row(r)
	}
	return out, nil
}

// column is one of the six name columns of BR70.
type column struct {
	name string // table.column, as the report names it
	read reader
}

var columns = []column{
	{"employees.full_name", func(ctx context.Context, q *store.Queries, after string, size int64) ([]row, error) {
		return toRows(q.ScanEmployeeFullNames(ctx, store.ScanEmployeeFullNamesParams{After: after, BatchSize: size}))
	}},
	{"employees.preferred_name", func(ctx context.Context, q *store.Queries, after string, size int64) ([]row, error) {
		return toRows(q.ScanEmployeePreferredNames(ctx, store.ScanEmployeePreferredNamesParams{After: after, BatchSize: size}))
	}},
	{"employees.birth_place", func(ctx context.Context, q *store.Queries, after string, size int64) ([]row, error) {
		return toRows(q.ScanEmployeeBirthPlaces(ctx, store.ScanEmployeeBirthPlacesParams{After: after, BatchSize: size}))
	}},
	{"users.first_name", func(ctx context.Context, q *store.Queries, after string, size int64) ([]row, error) {
		return toRows(q.ScanUserFirstNames(ctx, store.ScanUserFirstNamesParams{After: after, BatchSize: size}))
	}},
	{"users.last_name", func(ctx context.Context, q *store.Queries, after string, size int64) ([]row, error) {
		return toRows(q.ScanUserLastNames(ctx, store.ScanUserLastNamesParams{After: after, BatchSize: size}))
	}},
	{"positions.name", readPositions},
}

// readPositions is shared by the column scan and the collision passes.
func readPositions(ctx context.Context, q *store.Queries, after string, size int64) ([]row, error) {
	return toRows(q.ScanPositionNames(ctx, store.ScanPositionNamesParams{After: after, BatchSize: size}))
}

type columnCount struct {
	name             string
	scanned, changed int
}

type runCounts struct {
	columns []columnCount
	groups  int
}

// reportOut is the destination of the report lines: the terminal, or one new file under /tmp. A file report is written
// to a private directory beside its final name first. It gets its final name only when the whole run succeeded (BR81).
type reportOut struct {
	w          *bufio.Writer
	file       *os.File
	root       *os.Root // the parent directory of the final name, inside /tmp
	stage      *os.Root // the private directory
	stageDir   string   // its name inside the parent directory
	rel        string   // the final name inside the parent directory
	countsOnly bool
}

// openReport stages the file of --out in a new private directory (mode 0700) in the parent directory of the final
// name, through os.OpenRoot("/tmp"). The operating system limits every resolution to /tmp, so there is no earlier
// check to outrun.
func openReport(opts options, stdout io.Writer) (*reportOut, error) {
	if opts.out == "" {
		return &reportOut{w: bufio.NewWriter(stdout), countsOnly: opts.countsOnly}, nil
	}
	clean := filepath.Clean(opts.out)
	rel, err := filepath.Rel(reportRoot, clean)
	if !filepath.IsAbs(clean) || err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, errors.New("--out must name a new file under " + reportRoot)
	}
	root, err := os.OpenRoot(reportRoot)
	if err != nil {
		return nil, errors.New("cannot open " + reportRoot)
	}
	if beforeOpen != nil {
		beforeOpen()
	}
	// A fast refusal: the final name is taken, or its directory is missing. Publishing still refuses a taken name.
	if _, err := root.Lstat(rel); err == nil {
		_ = root.Close()
		return nil, errors.New("cannot create the --out file (it must be new, under " + reportRoot + ")")
	}
	// The private directory lives in the parent of the final name, so the staged file and its final name share one
	// mount and the hard link cannot fail with EXDEV when the parent is a separate mount under /tmp (ntbe-r2-s2-F1).
	// OpenRoot on the parent resolves inside /tmp, so a symlink that leaves /tmp is refused.
	parent, err := root.OpenRoot(filepath.Dir(rel))
	_ = root.Close()
	if err != nil {
		return nil, errors.New("cannot create the --out file (it must be new, under " + reportRoot + ")")
	}

	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		_ = parent.Close()
		return nil, errors.New("cannot create the --out file")
	}
	stageDir := ".nametidy-" + hex.EncodeToString(suffix)
	if err := parent.Mkdir(stageDir, 0o700); err != nil {
		_ = parent.Close()
		return nil, errors.New("cannot create the --out file (it must be new, under " + reportRoot + ")")
	}
	out := &reportOut{root: parent, stageDir: stageDir, rel: filepath.Base(rel), countsOnly: opts.countsOnly}
	if out.stage, err = parent.OpenRoot(stageDir); err != nil {
		_ = out.cleanup()
		return nil, errors.New("cannot create the --out file")
	}
	if out.file, err = out.stage.OpenFile(stagedName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err != nil {
		_ = out.cleanup()
		return nil, errors.New("cannot create the --out file")
	}
	out.w = bufio.NewWriter(out.file)
	return out, nil
}

// changeLine writes `column<TAB>id<TAB>%q before<TAB>%q after`. %q quotes control characters, so a name cannot forge a line.
func (r *reportOut) changeLine(name, id, before, after string) error {
	if r.countsOnly {
		return nil
	}
	_, err := fmt.Fprintf(r.w, "%s\t%s\t%q\t%q\n", name, id, before, after)
	return err
}

// collisionLine writes `positions.name<TAB>id<TAB>%q name<TAB>group number`.
func (r *reportOut) collisionLine(id, name string, group int) error {
	if r.countsOnly {
		return nil
	}
	_, err := fmt.Fprintf(r.w, "positions.name\t%s\t%q\t%d\n", id, name, group)
	return err
}

// close flushes the report. A file report gets its final name with a hard link, which refuses a name that exists, so
// the command never replaces or removes an entry that it did not create. Any failure removes the staged file (BR81).
func (r *reportOut) close() error {
	err := r.w.Flush()
	if r.file == nil {
		return err
	}
	err = errors.Join(err, r.file.Close())
	if err == nil {
		if beforePublish != nil {
			beforePublish()
		}
		if r.root.Link(r.stageDir+"/"+stagedName, r.rel) != nil {
			err = errors.New("cannot create the --out file (it must be new, under " + reportRoot + ")")
		}
	}
	return errors.Join(err, r.cleanup())
}

// discard drops a partial report: only the staged file and its private directory are removed.
func (r *reportOut) discard() {
	if r.file == nil {
		return
	}
	_ = r.file.Close()
	_ = r.cleanup()
}

// cleanup removes the staged file and its private directory, and closes both roots.
func (r *reportOut) cleanup() error {
	var err error
	if r.stage != nil {
		err = ignoreMissing(r.stage.Remove(stagedName))
		err = errors.Join(err, r.stage.Close())
	}
	err = errors.Join(err, ignoreMissing(r.root.Remove(r.stageDir)), r.root.Close())
	return err
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// forEachBatch reads a table in keyset batches in key order and calls fn for each row.
func forEachBatch(ctx context.Context, q *store.Queries, read reader, size int, fn func(id, value string) error) error {
	last := ""
	for {
		rows, err := read(ctx, q, last, int64(size))
		if err != nil {
			return fmt.Errorf("read a batch: %w", err)
		}
		for _, r := range rows {
			last = r.ID
			if err := fn(r.ID, r.Value); err != nil {
				return err
			}
		}
		if afterBatch != nil {
			afterBatch()
		}
		if len(rows) < size {
			return nil
		}
	}
}

func scanColumn(ctx context.Context, q *store.Queries, c column, rules nametidy.Rules, opts options, report *reportOut) (columnCount, error) {
	count := columnCount{name: c.name}
	err := forEachBatch(ctx, q, c.read, opts.batchSize, func(id, value string) error {
		count.scanned++
		after := nametidy.Tidy(value, rules)
		if after == value {
			return nil
		}
		count.changed++
		return report.changeLine(c.name, id, value, after)
	})
	return count, err
}

// printCounts prints the counts per column and the collision groups. It prints no name, no id, and no member (BR81).
// It returns the first write error, so a failed write ends the run with exit 1 (G06).
func printCounts(w io.Writer, counts runCounts) error {
	for _, c := range counts.columns {
		if _, err := fmt.Fprintf(w, "%s scanned %d, changed %d\n", c.name, c.scanned, c.changed); err != nil {
			return err
		}
	}
	if counts.groups == 1 {
		_, err := fmt.Fprintln(w, "1 collision group")
		return err
	}
	_, err := fmt.Fprintf(w, "%d collision groups\n", counts.groups)
	return err
}
