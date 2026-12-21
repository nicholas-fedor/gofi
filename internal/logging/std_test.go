// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lockedBuffer is a buffer the test reads while a goroutine writes to it.
type lockedBuffer struct {
	// mu guards the buffer.
	mu sync.Mutex
	// buf holds what was written.
	buf bytes.Buffer
}

// Write appends p.
//
// Parameters:
//   - p: the bytes written.
//
// Returns:
//   - int: len(p).
//   - error: always nil.
func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

// String returns what was written.
//
// Returns:
//   - string: the bytes written so far.
func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// TestCaptureStd covers that the standard logger's lines are written to the log while the capture
// runs, and that stop puts its output and flags back. It changes the global standard logger, so it
// does not run in parallel.
func TestCaptureStd(t *testing.T) {
	out, flags := log.Writer(), log.Flags()

	var buf lockedBuffer

	logger := zerolog.New(&buf)
	stop := captureStd(t.Context(), &logger)

	log.Printf("frame.Frame.parseHeader: sample rate %d", 176400)
	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), "sample rate 176400")
	}, time.Second, time.Millisecond)

	stop()

	assert.Equal(t, out, log.Writer())
	assert.Equal(t, flags, log.Flags())
	assert.Contains(t, buf.String(), `"level":"warn"`)
	assert.Contains(t, buf.String(), `"line":"frame.Frame.parseHeader: sample rate 176400"`)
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
		{level: "debug", want: "sample rate 176400\n"},
	}

	for _, tt := range tests {
		var stderr bytes.Buffer

		QuietStd(tt.level, &stderr)
		log.Printf("sample rate %d", 176400)

		assert.Contains(t, stderr.String(), tt.want, tt.level)

		if tt.want == "" {
			assert.Empty(t, stderr.String(), tt.level)
		}
	}
}

// TestStdWriterNeverBlocks covers that a line printed while the previous one waits is dropped at
// once, so the audio thread never waits on the log.
func TestStdWriterNeverBlocks(t *testing.T) {
	t.Parallel()

	writer := stdWriter{lines: make(chan string, 1)}

	for range 3 {
		n, err := writer.Write([]byte("warning\n"))
		require.NoError(t, err)
		assert.Equal(t, len("warning\n"), n)
	}

	assert.Len(t, writer.lines, 1)
}

// TestWriteStd covers that each distinct line is written once up to the limit, that the first
// line past it writes one warning that later lines are left out, and that the loop ends with its
// context.
func TestWriteStd(t *testing.T) {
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
			lines := make(chan string)
			ctx, cancel := context.WithCancel(t.Context())

			var wg sync.WaitGroup

			wg.Go(func() { writeStd(ctx, lines, &logger) })

			// Unbuffered sends return once the loop has taken each line.
			for _, line := range tt.lines {
				lines <- line
			}

			cancel()
			wg.Wait()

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
