// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"errors"
	"strings"
)

// execSplitter splits an Exec value one byte at a time.
type execSplitter struct {
	// args are the arguments so far.
	args []string
	// current is the argument being read.
	current strings.Builder
	// quoted reports whether the reader is inside double quotes.
	quoted bool
	// started reports whether an argument was begun, an empty quoted one too.
	started bool
}

// ErrBadExec is returned for an Exec line whose quoting does not parse.
var ErrBadExec = errors.New("desktop entry Exec does not parse")

// splitExec splits an Exec value, its string escapes already expanded, into its arguments, as
// the Desktop Entry Specification quotes them: a double-quoted argument takes \", \`, \$ and \\
// as the character after the backslash, and the field codes, which gofi fills with nothing, are
// left out. An argument that was only a field code goes, and %% stands for %.
//
// Parameters:
//   - line: the Exec value.
//
// Returns:
//   - []string: the arguments.
//   - error: [ErrBadExec] for an unterminated quote or a trailing backslash in quotes.
func splitExec(line string) ([]string, error) {
	var split execSplitter

	for i := 0; i < len(line); i++ {
		next, err := split.take(line, i)
		if err != nil {
			return nil, err
		}

		i = next
	}

	if split.quoted {
		return nil, ErrBadExec
	}

	split.flush()

	return split.args, nil
}

// flush ends the argument being read, if one was begun.
func (s *execSplitter) flush() {
	if s.started {
		s.args = appendArg(s.args, s.current.String())
		s.current.Reset()

		s.started = false
	}
}

// take reads the byte at i of line.
//
// Parameters:
//   - line: the Exec value.
//   - i: the byte's place.
//
// Returns:
//   - int: the place of the last byte read, past i after an escape.
//   - error: [ErrBadExec] for a backslash that ends the line inside quotes.
func (s *execSplitter) take(line string, i int) (int, error) {
	char := line[i]

	switch {
	case s.quoted && char == '\\':
		if i+1 == len(line) {
			return i, ErrBadExec
		}

		s.current.WriteByte(line[i+1])

		return i + 1, nil
	case char == '"':
		s.quoted, s.started = !s.quoted, true
	case !s.quoted && (char == ' ' || char == '\t'):
		s.flush()
	default:
		s.current.WriteByte(char)

		s.started = true
	}

	return i, nil
}

// appendArg appends an argument with its field codes left out, unless it was only field codes.
//
// Parameters:
//   - args: the arguments so far.
//   - arg: the argument.
//
// Returns:
//   - []string: the arguments.
func appendArg(args []string, arg string) []string {
	if !strings.Contains(arg, "%") {
		return append(args, arg)
	}

	var out strings.Builder

	codes := false

	for i := 0; i < len(arg); i++ {
		if arg[i] != '%' || i+1 == len(arg) {
			out.WriteByte(arg[i])

			continue
		}

		i++

		if arg[i] == '%' {
			out.WriteByte('%')
		} else {
			codes = true
		}
	}

	if codes && out.Len() == 0 {
		return args
	}

	return append(args, out.String())
}
