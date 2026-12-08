// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/format"
)

// Flags holds --json, which has a command print its result as JSON.
type Flags struct {
	// JSON prints the result as JSON.
	JSON bool
}

// Table writes rows whose columns line up, two spaces apart.
type Table struct {
	// writer lines the columns up.
	writer *tabwriter.Writer
	// err is the first write failure.
	err error
}

// columnGap is the space between two columns.
const columnGap = 2

// Line writes formatted text with every control character but newline and tab replaced, which
// stops text from a tag, a station or a server from sending the terminal escape sequences.
//
// Parameters:
//   - out: where the text goes.
//   - layout: the format.
//   - args: the values.
//
// Returns:
//   - error: the write failure.
func Line(out io.Writer, layout string, args ...any) error {
	_, err := io.WriteString(out, format.Printable(fmt.Sprintf(layout, args...), "\n\t"))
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

// Row adds a row of cells with every control character in them replaced, as [Line] does. That
// includes tabs and newlines, which would break the columns.
//
// Parameters:
//   - cells: the row's cells, one per column.
func (t *Table) Row(cells ...string) {
	if t.err != nil {
		return
	}

	safe := make([]string, 0, len(cells))
	for _, cell := range cells {
		safe = append(safe, format.Printable(cell, ""))
	}

	_, t.err = io.WriteString(t.writer, strings.Join(safe, "\t")+"\n")
}

// Bind registers --json.
//
// Parameters:
//   - flags: the command's flag set.
//   - usage: the flag's help, which says what the command prints as JSON.
func (f *Flags) Bind(flags *pflag.FlagSet, usage string) {
	// --json: Print the result as JSON.
	flags.BoolVarP(&f.JSON, "json", "", false, usage)
}
