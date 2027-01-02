// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"io"
	"log"
	"strings"

	"github.com/rs/zerolog"
)

// stdWriter writes what the standard logger prints to the log. The standard logger makes one call at a
// time.
type stdWriter struct {
	// logger receives the lines.
	logger *zerolog.Logger
	// seen are the lines written so far.
	seen map[string]struct{}
	// capped is whether the warning that later lines are left out was written.
	capped bool
}

// maxStdLines is how many distinct lines of the standard logger the log takes. A library that
// prints a new line each time, such as one with a counter in it, then stops reaching the log.
const maxStdLines = 64

// QuietStd keeps what libraries print with the standard library's log package off the terminal for
// a command.
//
// When level is debug, it prints those lines to stderr instead. The HTTP client prints a
// warning when a server sends bytes on an idle connection, which would otherwise show among a
// command's results. [Start] takes the standard logger over while the TUI runs, and gives it back as
// QuietStd left it.
//
// Parameters:
//   - level: the log level, such as info or debug.
//   - stderr: where the lines go at the debug level.
func QuietStd(level string, stderr io.Writer) {
	if level == zerolog.LevelDebugValue {
		log.SetOutput(stderr)

		return
	}

	log.SetOutput(io.Discard)
}

// captureStd sends what the standard library's log package prints to logger until the returned stop
// runs.
//
// That keeps it off stderr, which the TUI uses for the screen. Some libraries print with it, such
// as the HTTP client, which warns when a server sends bytes on an idle connection.
//
// Each distinct line is written once, at the warn level. The first new line after 64 of them writes one
// warning that later lines are left out. The warning shows a reader that the log is incomplete.
//
// Parameters:
//   - logger: receives the lines.
//
// Returns:
//   - func(): puts the standard logger's output and flags back.
func captureStd(logger *zerolog.Logger) func() {
	out, flags := log.Writer(), log.Flags()

	// The standard logger adds no time to its lines, since the log's entries have one.
	log.SetFlags(0)
	log.SetOutput(&stdWriter{logger: logger, seen: make(map[string]struct{}, maxStdLines), capped: false})

	return func() {
		log.SetOutput(out)
		log.SetFlags(flags)
	}
}

// Write writes a line to the log unless it is a repeated line or one too many.
//
// Parameters:
//   - line: the line the standard logger printed.
//
// Returns:
//   - int: the length of the line, since a line left out is not an error.
//   - error: always nil.
func (w *stdWriter) Write(line []byte) (int, error) {
	text := strings.TrimSpace(string(line))

	_, known := w.seen[text]

	switch {
	case known, w.capped:
	case len(w.seen) >= maxStdLines:
		w.capped = true

		w.logger.Warn().Int("lines", maxStdLines).Msg("libraries printed too much: later lines are left out")
	default:
		w.seen[text] = struct{}{}

		w.logger.Warn().Str("line", text).Msg("a library printed to the standard log")
	}

	return len(line), nil
}
