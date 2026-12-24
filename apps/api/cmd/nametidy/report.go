package main

import (
	"bufio"
	"context"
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

// beforeOpen is a test hook. It is nil in production. It runs after every preparation and path validation step and
// immediately before the report file is created, so a test can swap a validated directory for a symlink (BR81).
var beforeOpen func()

// afterBatch is a test hook. It is nil in production. It runs after each batch read, so a test can commit a change
// between two batches and check that the run keeps its snapshot (AC171).
var afterBatch func()

// afterOpen is a test hook. It is nil in production. It runs right after the report file is created, so a test can
// move its parent directory and check that the file stays inside /tmp (BR81, ntbe-r3-s0-F1).
var afterOpen func()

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

// reportOut is the destination of the report lines: the terminal, or one new file under /tmp. The file is created at
// its final name through one os.Root of /tmp that stays open for the whole run, so no rename or link can follow a
// directory that moves. A failed run removes the file through the same root (BR81).
type reportOut struct {
	w          *bufio.Writer
	file       *os.File
	root       *os.Root // /tmp, open until the report is closed or discarded
	rel        string   // the final name under /tmp
	countsOnly bool
}

// openReport creates the file of --out with O_CREATE|O_EXCL through os.OpenRoot("/tmp"). The operating system limits
// every resolution to /tmp and the exclusive create refuses a name that exists, so there is no earlier check to
// outrun and no entry of another process is replaced.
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
	file, err := root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = root.Close()
		return nil, errors.New("cannot create the --out file (it must be new, under " + reportRoot + ")")
	}
	if afterOpen != nil {
		afterOpen()
	}
	return &reportOut{w: bufio.NewWriter(file), file: file, root: root, rel: rel, countsOnly: opts.countsOnly}, nil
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

// close flushes, syncs, and closes the report. A write, sync, or close error removes the file through the same root,
// so a failed run leaves no report at the final name (BR81, ntbe-r3-s0-F1).
func (r *reportOut) close() error {
	err := r.w.Flush()
	if r.file == nil {
		return err
	}
	err = errors.Join(err, r.file.Sync(), r.file.Close())
	if err != nil {
		err = errors.Join(err, r.remove())
	}
	return errors.Join(err, r.root.Close())
}

// discard drops a partial report: the file that this command created is removed through the open root.
func (r *reportOut) discard() {
	if r.file == nil {
		return
	}
	_ = r.file.Close()
	_ = r.remove()
	_ = r.root.Close()
}

// remove deletes the file that openReport created, by its name under the open root.
func (r *reportOut) remove() error {
	return ignoreMissing(r.root.Remove(r.rel))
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
