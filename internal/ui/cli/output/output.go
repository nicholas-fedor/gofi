// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

// Table writes rows whose columns line up, two spaces apart.
type Table struct {
	// writer lines the columns up.
	writer *tabwriter.Writer
	// err is the first write failure.
	err error
}

// columnGap is the space between two columns.
const columnGap = 2

// Line writes formatted text.
//
// Parameters:
//   - out: where the text goes.
//   - format: the format.
//   - args: the values.
//
// Returns:
//   - error: the write failure.
func Line(out io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(out, format, args...)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}

// NewTable returns a table that writes to out once flushed.
//
// Parameters:
//   - out: where the table goes.
//
// Returns:
//   - *Table: the table.
func NewTable(out io.Writer) *Table {
	return &Table{writer: tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0), err: nil}
}

// Flush writes the table out with its columns lined up.
//
// Returns:
//   - error: the write failure.
func (t *Table) Flush() error {
	err := errors.Join(t.err, t.writer.Flush())
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}

// Row adds a row of cells.
//
// Parameters:
//   - cells: the row's cells, one per column.
func (t *Table) Row(cells ...string) {
	if t.err != nil {
		return
	}

	_, t.err = io.WriteString(t.writer, strings.Join(cells, "\t")+"\n")
}
