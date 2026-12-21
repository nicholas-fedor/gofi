// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"io"
	"log"
	"strings"
	"sync"

	"github.com/rs/zerolog"
)

// stdWriter hands what the standard logger prints to the goroutine that writes it to the log.
type stdWriter struct {
	// lines carries one line at a time.
	lines chan string
}

// maxStdLines is how many distinct lines of the standard logger the log takes. A library that
// prints a new line each time, such as one with a counter in it, then stops reaching the log.
const maxStdLines = 64

// QuietStd keeps what libraries print with the standard library's log package off the terminal for
// a command.
//
// When level is debug, it prints those lines to stderr instead. The FLAC decoder prints a warning
// for each frame of a track at 176.4 kHz or 24 kHz, which a scan or a probe would otherwise show
// once per file. [Start] takes the standard logger over while the TUI runs, and gives it back as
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
// as the FLAC decoder, which warns once per frame of a track at 176.4 kHz or 24 kHz.
//
// Those calls come from the audio thread, where printing must not block or write a file. Each line
// goes over a 1-slot channel with a non-blocking send. A line is dropped while the
// line before it waits. A goroutine writes each of the first 64 distinct lines once at warn
// level. One more warning says when later lines are left out.
//
// Parameters:
//   - ctx: ends the goroutine when it is canceled.
//   - logger: receives the lines.
//
// Returns:
//   - func(): puts the standard logger's output and flags back, and waits for the goroutine.
func captureStd(ctx context.Context, logger *zerolog.Logger) func() {
	ctx, cancel := context.WithCancel(ctx)

	out, flags := log.Writer(), log.Flags()
	writer := stdWriter{lines: make(chan string, 1)}

	// The standard logger adds no time to its lines, since the log's entries have one.
	log.SetFlags(0)
	log.SetOutput(writer)

	var wg sync.WaitGroup

	wg.Go(func() { writeStd(ctx, writer.lines, logger) })

	return func() {
		log.SetOutput(out)
		log.SetFlags(flags)
		cancel()
		wg.Wait()
	}
}

// Write hands line to the goroutine, or drops it while the previous line waits.
//
// Parameters:
//   - line: the line the standard logger printed.
//
// Returns:
//   - int: len(line), since a dropped line is not an error.
//   - error: always nil.
func (w stdWriter) Write(line []byte) (int, error) {
	select {
	case w.lines <- string(line):
	default:
	}

	return len(line), nil
}

// writeStd writes each distinct line to the log once, until the context is canceled. The first new
// line after 64 distinct ones writes one warning that later lines are left out. The warning shows a
// reader that the log is incomplete.
//
// Parameters:
//   - ctx: ends the loop.
//   - lines: the lines the standard logger printed.
//   - logger: receives them.
func writeStd(ctx context.Context, lines <-chan string, logger *zerolog.Logger) {
	seen := make(map[string]struct{}, maxStdLines)
	capped := false

	for {
		select {
		case <-ctx.Done():
			return
		case line := <-lines:
			line = strings.TrimSpace(line)

			_, known := seen[line]

			switch {
			case known, capped:
			case len(seen) >= maxStdLines:
				capped = true

				logger.Warn().Int("lines", maxStdLines).Msg("libraries printed too much: later lines are left out")
			default:
				seen[line] = struct{}{}

				logger.Warn().Str("line", line).Msg("a library printed to the standard log")
			}
		}
	}
}
