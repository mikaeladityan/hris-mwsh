package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

// reportRoot is the only directory that a report file may live in (BR81).
const reportRoot = "/tmp"

// beforeOpen is a test hook. It is nil in production. It runs after every preparation and path validation step and
// immediately before the report file is created, so a test can swap a validated directory for a symlink (BR81).
var beforeOpen func()

// afterBatch is a test hook. It is nil in production. It runs after each batch read, so a test can commit a change
// between two batches and check that the run keeps its snapshot (AC171).
var afterBatch func()

// column is one of the six name columns of BR70. The queries are fixed text: no part of a query comes from input.
// The keyset read is `WHERE id > $1 ORDER BY id LIMIT $2`, so no query runs per row and no table is held in memory (D09).
type column struct {
	name  string // table.column, as the report names it
	query string
}

var columns = []column{
	{"employees.full_name", `SELECT id, full_name FROM employees WHERE id > $1 AND full_name IS NOT NULL ORDER BY id LIMIT $2`},
	{"employees.preferred_name", `SELECT id, preferred_name FROM employees WHERE id > $1 AND preferred_name IS NOT NULL ORDER BY id LIMIT $2`},
	{"employees.birth_place", `SELECT id, birth_place FROM employees WHERE id > $1 AND birth_place IS NOT NULL ORDER BY id LIMIT $2`},
	{"users.first_name", `SELECT id, first_name FROM users WHERE id > $1 AND first_name IS NOT NULL ORDER BY id LIMIT $2`},
	{"users.last_name", `SELECT id, last_name FROM users WHERE id > $1 AND last_name IS NOT NULL ORDER BY id LIMIT $2`},
	{"positions.name", positionsQuery},
}

// positionsQuery is shared by the column scan and the collision passes.
const positionsQuery = `SELECT id, name FROM positions WHERE id > $1 AND name IS NOT NULL ORDER BY id LIMIT $2`

type columnCount struct {
	name             string
	scanned, changed int
}

type runCounts struct {
	columns []columnCount
	groups  int
}

// reportOut is the destination of the report lines: the terminal, or one new file under /tmp.
type reportOut struct {
	w          *bufio.Writer
	file       *os.File
	root       *os.Root
	rel        string
	countsOnly bool
}

// openReport opens the file of --out through os.OpenRoot("/tmp") and Root.OpenFile with O_EXCL and mode 0600. The
// operating system limits the resolution to /tmp while it creates the file, so there is no earlier check to outrun.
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

func (r *reportOut) close() error {
	err := r.w.Flush()
	if r.file != nil {
		err = errors.Join(err, r.file.Close(), r.root.Close())
	}
	return err
}

// discard drops a partial report: the file is closed and removed.
func (r *reportOut) discard() {
	if r.file == nil {
		return
	}
	_ = r.file.Close()
	_ = r.root.Remove(r.rel)
	_ = r.root.Close()
}

// forEachBatch reads a table in keyset batches in key order and calls fn for each row.
func forEachBatch(ctx context.Context, tx pgx.Tx, query string, size int, fn func(id, value string) error) error {
	last := ""
	for {
		rows, err := tx.Query(ctx, query, last, size)
		if err != nil {
			return fmt.Errorf("read a batch: %w", err)
		}
		n := 0
		for rows.Next() {
			var id, value string
			if err := rows.Scan(&id, &value); err != nil {
				rows.Close()
				return fmt.Errorf("read a batch: %w", err)
			}
			n++
			last = id
			if err := fn(id, value); err != nil {
				rows.Close()
				return err
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("read a batch: %w", err)
		}
		if afterBatch != nil {
			afterBatch()
		}
		if n < size {
			return nil
		}
	}
}

func scanColumn(ctx context.Context, tx pgx.Tx, c column, rules nametidy.Rules, opts options, report *reportOut) (columnCount, error) {
	count := columnCount{name: c.name}
	err := forEachBatch(ctx, tx, c.query, opts.batchSize, func(id, value string) error {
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
func printCounts(w io.Writer, counts runCounts) {
	for _, c := range counts.columns {
		fmt.Fprintf(w, "%s scanned %d, changed %d\n", c.name, c.scanned, c.changed)
	}
	if counts.groups == 1 {
		fmt.Fprintln(w, "1 collision group")
		return
	}
	fmt.Fprintf(w, "%d collision groups\n", counts.groups)
}
