// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"unicode"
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

// Line writes formatted text, with every control character but newline and tab replaced, so
// that text from a tag, a station or a server cannot send the terminal escape sequences.
//
// Parameters:
//   - out: where the text goes.
//   - format: the format.
//   - args: the values.
//
// Returns:
//   - error: the write failure.
func Line(out io.Writer, format string, args ...any) error {
	_, err := io.WriteString(out, clean(fmt.Sprintf(format, args...), "\n\t"))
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

// Row adds a row of cells, with every control character in them replaced, as [Line] does,
// including tabs and newlines, which would break the columns.
//
// Parameters:
//   - cells: the row's cells, one per column.
func (t *Table) Row(cells ...string) {
	if t.err != nil {
		return
	}

	safe := make([]string, 0, len(cells))
	for _, cell := range cells {
		safe = append(safe, clean(cell, ""))
	}

	_, t.err = io.WriteString(t.writer, strings.Join(safe, "\t")+"\n")
}

// clean returns text with each control character, other than those in keep, replaced by a
// space, and each byte that is not UTF-8 by U+FFFD. Escape sequences then reach the terminal
// as text.
//
// Parameters:
//   - text: the text.
//   - keep: the control characters to leave as they are.
//
// Returns:
//   - string: the text, safe to print.
func clean(text, keep string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !strings.ContainsRune(keep, r) {
			return ' '
		}

		return r
	}, text)
}
