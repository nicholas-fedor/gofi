// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"context"
	"os"

	"golang.org/x/term"
)

// input is a terminal's input with the mouse reports the program's decoder cannot read made
// readable.
//
// A terminal that reports the pointer in pixels reports a pointer outside its window with a
// negative coordinate. The decoder takes no minus sign in a report. It gives the report up there
// and reads the rest as typed keys.
//
// The last of those is the m that ends a release and mutes. To prevent that, the input reads each
// negative coordinate as 0, the window's edge.
//
// It stays a file to the program, which puts the terminal in raw mode through its descriptor.
type input struct {
	// ctx ends once the program has to give the terminal up.
	ctx context.Context //nolint:containedctx // A handover takes it along with the input.
	// file is the terminal.
	file *os.File
	// at is where the bytes read so far stand in a mouse report.
	at reportState
}

// reportState is where a byte stream stands in an SGR mouse report, which is ESC [ < and three
// numbers separated by semicolons and then M or m.
type reportState int

// Where a byte stream stands in an SGR mouse report.
const (
	// outside is anywhere but in a report or the start of one.
	outside reportState = iota
	// escaped is after ESC.
	escaped
	// opened is after ESC [.
	opened
	// inReport is after ESC [ <, among the report's numbers.
	inReport
	// inNegative is among the digits of a negative number of a report.
	inNegative
)

// escape is the byte that starts an escape sequence.
const escape = 0x1b

// newInput returns the input of a terminal.
//
// Parameters:
//   - ctx: ends once the program has to give the terminal up.
//   - file: the terminal. The caller closes it.
//
// Returns:
//   - *input: the input.
func newInput(ctx context.Context, file *os.File) *input {
	return &input{ctx: ctx, file: file, at: outside}
}

// Close closes the terminal.
//
// Returns:
//   - error: the close failure.
func (i *input) Close() error {
	return i.file.Close() //nolint:wrapcheck // The file names itself in its failures.
}

// Fd returns the terminal's descriptor.
//
// Returns:
//   - uintptr: the descriptor.
func (i *input) Fd() uintptr {
	return i.file.Fd()
}

// Name returns the terminal's file name.
//
// Returns:
//   - string: the name.
func (i *input) Name() string {
	return i.file.Name()
}

// Read reads from the terminal, with each negative coordinate of a mouse report as 0. A report may
// come apart over several reads.
//
// Parameters:
//   - buf: takes the bytes read.
//
// Returns:
//   - int: how many bytes were put in the buffer, which is fewer than the terminal sent where a
//     negative coordinate was read, and may be 0.
//   - error: the read failure, bare as the terminal gave it.
func (i *input) Read(buf []byte) (int, error) {
	read, err := i.file.Read(buf)

	kept := 0

	for _, char := range buf[:read] {
		if out, keep := i.at.take(char); keep {
			buf[kept] = out
			kept++
		}
	}

	return kept, err //nolint:wrapcheck // A reader hands on a bare io.EOF.
}

// Write writes to the terminal.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - int: how many bytes were written.
//   - error: the write failure.
func (i *input) Write(data []byte) (int, error) {
	return i.file.Write(data) //nolint:wrapcheck // The file names itself in its failures.
}

// release returns the terminal for a reader that takes what is typed as it is, such as a prompt.
//
// The input forgets a mouse report it has read only the start of, since the rest goes to that reader.
//
// Returns:
//   - *[os.File]: the terminal.
func (i *input) release() *os.File {
	i.at = outside

	return i.file
}

// take takes the next byte of the stream and moves the state on.
//
// Parameters:
//   - char: the byte.
//
// Returns:
//   - byte: the byte to hand on, which is char, or 0 in place of the minus sign of a report's
//     number.
//   - bool: false for a digit of a negative number, which is dropped.
func (s *reportState) take(char byte) (byte, bool) {
	if *s == inNegative {
		if isDigit(char) {
			return 0, false
		}

		*s = inReport
	}

	if *s == inReport && char == '-' {
		*s = inNegative

		return '0', true
	}

	*s = after(*s, char)

	return char, true
}

// after returns where the stream stands after a byte that is handed on as it came.
//
// Parameters:
//   - at: where the stream stood before the byte.
//   - char: the byte.
//
// Returns:
//   - reportState: where it stands now.
func after(at reportState, char byte) reportState {
	switch {
	case at == inReport && (isDigit(char) || char == ';'):
		return inReport
	case at == opened && char == '<':
		return inReport
	case at == escaped && char == '[':
		return opened
	case char == escape:
		return escaped
	default:
		return outside
	}
}

// isDigit reports whether a byte is a decimal digit.
//
// Parameters:
//   - char: the byte.
//
// Returns:
//   - bool: whether it is one of 0 to 9.
func isDigit(char byte) bool {
	return char >= '0' && char <= '9'
}

// readsTerminal reports whether a file is a terminal.
//
// Parameters:
//   - file: the file.
//
// Returns:
//   - bool: whether it is.
func readsTerminal(file *os.File) bool {
	return term.IsTerminal(int(file.Fd()))
}
