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

// reportRoot is the only directory that holds the private directory of a report (BR81). It is a variable only so that
// a test can point it at its own directory under /tmp; production code never changes it.
var reportRoot = "/tmp"

// afterBatch is a test hook. It is nil in production. It runs after each batch read, so a test can commit a change
// between two batches and check that the run keeps its snapshot (AC171).
var afterBatch func()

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

// reportOut is the destination of the report lines: the terminal, or one new file in a private directory under /tmp.
//
// With --out the command makes the directory itself with os.MkdirTemp("/tmp", "nametidy-"): mode 0700, a random name,
// owned by the operator. /tmp has the sticky bit, so no other user can rename or replace that directory, and the mode
// 0700 lets no other user add, replace, or remove an entry in it. The command opens an os.Root on the directory and
// keeps it open, and creates the report file once, at its final name, with O_CREATE|O_EXCL. It has no staging file,
// no link, and no rename, so there is no path that another process could change between a check and an action. A
// failed run removes the file through the same root and then the directory (BR81, ntbe-r5-s1-F1, F2, F3).
type reportOut struct {
	w          *bufio.Writer
	file       *os.File
	root       *os.Root // the private directory, open until the report is closed or discarded
	dir        string   // the private directory
	name       string   // the report file name inside it
	countsOnly bool
}

// reportFileName checks that --out is a plain file name. The directory is never caller-chosen (BR81). A control
// character (below 0x20, and 0x7f) is refused too, so the name cannot split the "report file: <path>" line (AC173).
func reportFileName(name string) error {
	bad := name == "." || name == ".." || name != filepath.Base(name) || strings.ContainsAny(name, "/\\") ||
		strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f })
	if bad {
		return errors.New("--out must be a file name without a path: the command makes the private directory under " + reportRoot)
	}
	return nil
}

// openReport makes the private directory and the report file of --out. It does not write into an existing directory.
func openReport(opts options, stdout io.Writer) (*reportOut, error) {
	if opts.out == "" {
		return &reportOut{w: bufio.NewWriter(stdout), countsOnly: opts.countsOnly}, nil
	}
	if err := reportFileName(opts.out); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(reportRoot, "nametidy-")
	if err != nil {
		return nil, errors.New("cannot create the private directory under " + reportRoot)
	}
	out := &reportOut{dir: dir, name: opts.out, countsOnly: opts.countsOnly}
	if out.root, err = os.OpenRoot(dir); err != nil {
		_ = os.Remove(dir)
		return nil, errors.New("cannot open the private directory")
	}
	if out.file, err = out.root.OpenFile(out.name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err != nil {
		_ = out.root.Close()
		_ = os.Remove(dir)
		return nil, errors.New("cannot create the report file")
	}
	out.w = bufio.NewWriter(out.file)
	return out, nil
}

// path is the final path of the report file, or "" when the report goes to the terminal.
func (r *reportOut) path() string {
	if r.file == nil {
		return ""
	}
	return filepath.Join(r.dir, r.name)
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

// close flushes, syncs, and closes the report file. A write, sync, or close error removes the file and the directory,
// so a failed run leaves no report (BR81).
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

// discard drops a partial report: the file and the private directory are removed.
func (r *reportOut) discard() {
	if r.file == nil {
		return
	}
	_ = r.file.Close()
	_ = r.remove()
	_ = r.root.Close()
}

// remove deletes the report file through the open root, then the private directory. Only this command can write in
// the directory, so the name leads to the file that it created. The directory goes only when it is empty.
func (r *reportOut) remove() error {
	err := ignoreMissing(r.root.Remove(r.name))
	parent, openErr := os.OpenRoot(filepath.Dir(r.dir))
	if openErr != nil {
		return errors.Join(err, openErr)
	}
	err = errors.Join(err, ignoreMissing(parent.Remove(filepath.Base(r.dir))))
	return errors.Join(err, parent.Close())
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
