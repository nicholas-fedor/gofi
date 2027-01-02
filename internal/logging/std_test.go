// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCaptureStd covers that the standard logger's lines are written to the log while the capture
// runs, and that stop puts its output and flags back. It changes the global standard logger, so it
// does not run in parallel.
func TestCaptureStd(t *testing.T) {
	out, flags := log.Writer(), log.Flags()

	var buf bytes.Buffer

	logger := zerolog.New(&buf)
	stop := captureStd(&logger)

	log.Printf("Unsolicited response received on idle HTTP channel starting with %q", "HTTP")
	stop()

	assert.Equal(t, out, log.Writer())
	assert.Equal(t, flags, log.Flags())
	assert.Contains(t, buf.String(), `"level":"warn"`)
	assert.Contains(t, buf.String(), `"line":"Unsolicited response received on idle HTTP channel starting with \"HTTP\""`)
}

// TestQuietStd covers the standard logger in a command. It is silent below the debug level and
// writes to stderr at it. The test changes the global standard logger, so it does not run in
// parallel.
func TestQuietStd(t *testing.T) {
	out := log.Writer()
	t.Cleanup(func() { log.SetOutput(out) })

	tests := []struct {
		level string
		want  string
	}{
		{level: "info", want: ""},
		{level: "debug", want: "idle HTTP channel\n"},
	}

	for _, tt := range tests {
		var stderr bytes.Buffer

		QuietStd(tt.level, &stderr)
		log.Print("idle HTTP channel")

		assert.Contains(t, stderr.String(), tt.want, tt.level)

		if tt.want == "" {
			assert.Empty(t, stderr.String(), tt.level)
		}
	}
}

// TestStdWriter covers that each distinct line is written once up to the limit, and that the first
// line past it writes one warning that later lines are left out.
func TestStdWriter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lines []string
		want  int
		// capped is how many warnings say that later lines are left out.
		capped int
	}{
		{name: "repeated", lines: []string{"a\n", "a\n", "b\n", "a\n"}, want: 2, capped: 0},
		{name: "at the limit", lines: distinct(maxStdLines), want: maxStdLines, capped: 0},
		{name: "past the limit", lines: distinct(maxStdLines + 5), want: maxStdLines + 1, capped: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			logger := zerolog.New(&buf)
			writer := &stdWriter{logger: &logger, seen: make(map[string]struct{}), capped: false}

			for _, line := range tt.lines {
				written, err := writer.Write([]byte(line))
				require.NoError(t, err)
				assert.Equal(t, len(line), written)
			}

			assert.Equal(t, tt.want, strings.Count(buf.String(), "\n"))
			assert.Equal(t, tt.capped, strings.Count(buf.String(), "later lines are left out"))
		})
	}
}

// distinct returns n different lines.
//
// Parameters:
//   - n: how many lines.
//
// Returns:
//   - []string: the lines.
func distinct(n int) []string {
	lines := make([]string, 0, n)
	for i := range n {
		lines = append(lines, fmt.Sprintf("line %d\n", i))
	}

	return lines
}
