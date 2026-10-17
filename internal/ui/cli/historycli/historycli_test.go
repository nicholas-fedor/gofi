// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package historycli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// failingWriter fails every write.
type failingWriter struct{}

// errFull is what a full disk fails a write with.
var errFull = errors.New("disk full")

// Write fails.
//
// Returns:
//   - int: always 0.
//   - error: always errFull.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errFull
}

// played keeps n plays in a data directory, as a gofi that quit leaves them.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - n: how many plays.
func played(t *testing.T, data string, n int) {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	for i := range n {
		require.NoError(t, history.NewLog(sess.Store).Record(t.Context(), &history.Heard{
			Started: time.Unix(int64(i)*60, 0), StreamTitle: "", Heard: 30 * time.Second,
			Item: playback.Item{Source: "podcast", Ref: "7", Title: "Bonus", Artist: "Gofi Radio", Duration: time.Hour},
		}))
	}

	require.NoError(t, sess.Close())
}

// TestClearAsks covers the question history clear asks: it counts the plays, no keeps them, a
// confirmation that fails stops the clear, and yes clears them.
func TestClearAsks(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	played(t, data, 1)

	var (
		out   bytes.Buffer
		asked string
	)

	require.NoError(t, Clear(ctx, &out, data, func(question string) (bool, error) {
		asked = question

		return false, nil
	}))
	assert.Equal(t, "Clear the history of 1 play? [y/N] ", asked)
	assert.Equal(t, "Kept the history.\n", out.String())

	err := Clear(ctx, &out, data, func(string) (bool, error) { return false, errFull })
	require.ErrorIs(t, err, errFull)

	out.Reset()
	require.NoError(t, Clear(ctx, &out, data, func(string) (bool, error) { return true, nil }))
	assert.Equal(t, "Cleared 1 play.\n", out.String())
}

// TestTerminalConfirm covers asking without a terminal on standard input, which refuses with
// the history's own error.
func TestTerminalConfirm(t *testing.T) {
	t.Parallel()

	in, w, err := os.Pipe()
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = in.Close()
		_ = w.Close()
	})

	_, err = TerminalConfirm(in, io.Discard)("Clear? ")
	require.ErrorIs(t, err, ErrNeedsYes)
}

// TestList covers listing the newest plays up to a limit, which says how many it left out, and
// an empty history.
func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	sess, err := session.OpenReadOnly(ctx, data)
	require.NoError(t, err)
	require.NoError(t, List(ctx, &out, sess, 0))
	require.NoError(t, sess.Close())
	assert.Equal(t, "No plays yet.\n", out.String())

	played(t, data, 3)

	sess, err = session.OpenReadOnly(ctx, data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	out.Reset()
	require.NoError(t, List(ctx, &out, sess, 2))

	line := "  Bonus  Gofi Radio    1:00:00\n"
	assert.Equal(t, time.Unix(120, 0).Format(startedLayout)+line+time.Unix(60, 0).Format(startedLayout)+line+
		"The 2 newest of 3 plays.\n", out.String())
}

// TestListFails covers a listing whose output fails, and one of a database that is closed.
func TestListFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	played(t, data, 2)

	sess, err := session.OpenReadOnly(ctx, data)
	require.NoError(t, err)

	err = List(ctx, failingWriter{}, sess, 1)
	require.ErrorIs(t, err, errFull)

	require.NoError(t, sess.Close())

	err = List(ctx, io.Discard, sess, 0)
	require.Error(t, err)
}

// TestClock covers the lengths a listing shows.
func TestClock(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "-", clock(0))
	assert.Equal(t, "6:19", clock(6*time.Minute+19*time.Second))
	assert.Equal(t, "1:02:03", clock(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "1 play", plays(1))
	assert.Equal(t, "3 plays", plays(3))
}
