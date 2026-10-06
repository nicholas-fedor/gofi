// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debugplay

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

func TestParseKeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  []key
	}{
		{name: "letters", input: " nbrsq", want: []key{
			keyToggle, keyNext, keyPrev, keyRepeat, keyShuffle, keyQuit,
		}},
		{name: "volume", input: "+=-", want: []key{keyVolumeUp, keyVolumeUp, keyVolumeDown}},
		{name: "arrows", input: "\x1b[A\x1b[B\x1b[C\x1b[D", want: []key{
			keyVolumeUp, keyVolumeDown, keySeekForward, keySeekBack,
		}},
		{name: "ctrl-c", input: "\x03", want: []key{keyQuit}},
		{name: "unknown escape is skipped", input: "\x1b[Zn", want: []key{keyNext}},
		{name: "lone escape", input: "\x1b", want: nil},
		{name: "unknown bytes", input: "xyz", want: nil},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, parseKeys([]byte(tt.input)), tt.name)
	}
}

func TestReadKeys(t *testing.T) {
	t.Parallel()

	r, w, err := os.Pipe()
	require.NoError(t, err)

	defer r.Close()
	defer w.Close()

	keys := make(chan key)
	done := make(chan error, 1)

	go func() { done <- readKeys(t.Context(), r, keys) }()

	_, err = w.WriteString("n")
	require.NoError(t, err)
	assert.Equal(t, keyNext, <-keys)

	require.NoError(t, w.Close())
	require.Error(t, <-done, "a closed input stops the reader")
}

func TestReadKeysStopsOnCancel(t *testing.T) {
	t.Parallel()

	r, w, err := os.Pipe()
	require.NoError(t, err)

	defer r.Close()
	defer w.Close()

	ctx, cancel := context.WithCancel(t.Context())
	keys := make(chan key)
	done := make(chan error, 1)

	go func() { done <- readKeys(ctx, r, keys) }()

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("the reader did not notice cancellation")
	}
}

func TestStatusLine(t *testing.T) {
	t.Parallel()

	st := playback.State{
		Status:   playback.StatusPlaying,
		Position: 83 * time.Second,
		Duration: 296 * time.Second,
		Volume:   0.7,
	}
	assert.Equal(t, "playing 1:23 / 4:56  vol 70%", statusLine(&st))

	st.Status = playback.StatusPaused
	st.Repeat = playback.RepeatOne
	st.Shuffle = true
	st.Duration = 2*time.Hour + 5*time.Second
	assert.Equal(t, "paused  1:23 / 2:00:05  vol 70%  repeat one  shuffle", statusLine(&st))
}

func TestNextRepeat(t *testing.T) {
	t.Parallel()

	assert.Equal(t, playback.RepeatAll, nextRepeat(playback.RepeatOff))
	assert.Equal(t, playback.RepeatOne, nextRepeat(playback.RepeatAll))
	assert.Equal(t, playback.RepeatOff, nextRepeat(playback.RepeatOne))
	assert.Equal(t, playback.RepeatOff, nextRepeat(playback.Repeat(9)))
}

func TestRunWithoutFiles(t *testing.T) {
	t.Parallel()

	err := Run(t.Context(), Options{Out: &bytes.Buffer{}})
	require.ErrorIs(t, err, ErrNoFiles)
}

// TestWithFDKeepsDeadlines guards against File.Fd, which switches a descriptor to blocking mode
// and leaves the key reader stuck in read until the next key press.
func TestWithFDKeepsDeadlines(t *testing.T) {
	t.Parallel()

	r, w, err := os.Pipe()
	require.NoError(t, err)

	defer r.Close()
	defer w.Close()

	_, err = withFD(r, func(int) (*term.State, error) { return &term.State{}, nil })
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- readKeys(ctx, r, make(chan key)) }()

	// Let the reader block in Read before canceling.
	time.Sleep(3 * pollInterval)
	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("the reader is blocked in read")
	}
}
