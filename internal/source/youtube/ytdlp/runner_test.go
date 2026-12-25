// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// TestInstalledMissing covers the runner of the yt-dlp on the PATH when the PATH has none.
func TestInstalledMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := Installed().Path()
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)

	_, err = Installed().Version(t.Context())
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)

	require.ErrorIs(t, Installed().Read(t.Context(), nil, nil), toolchain.ErrNoYtdlp)

	_, err = Installed().Pipe(t.Context(), nil, nil)
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)

	assert.Empty(t, Installed().EJS(t.Context()))
}

// TestNote covers what the runs say of yt-dlp. A failure of its own counts until a run works, and ends
// what a source's Test proved. A failure of the video, the network, or a mix says nothing.
func TestNote(t *testing.T) {
	t.Parallel()

	runner := NewRunner(nil, nil)

	runner.Proved()
	runner.note(refusal.ErrUnavailable)
	runner.note(errLookup)
	runner.note(errMix)
	runner.note(errors.New("exit status 1"))
	require.NoError(t, runner.failure)
	assert.True(t, runner.proved)

	runner.note(ErrBadOutput)
	require.ErrorIs(t, runner.failure, ErrBadOutput)
	assert.False(t, runner.proved)

	runner.note(refusal.ErrUnavailable)
	require.Error(t, runner.failure, "a video that is gone does not clear yt-dlp's own failure")

	runner.note(nil)
	require.NoError(t, runner.failure)
	assert.False(t, runner.proved)
}

// TestDecode covers the last line yt-dlp prints, which is the JSON gofi reads, and output with none.
func TestDecode(t *testing.T) {
	t.Parallel()

	var found struct {
		ID string `json:"id"`
	}

	require.NoError(t, decode([]byte("noise\n{\"id\":\"a\"}\n\n"), &found))
	assert.Equal(t, "a", found.ID)

	for _, out := range []string{"", "\n\n", "WARNING: not json", "{\"id\":\"a\"}\nnoise"} {
		err := decode([]byte(out), &found)
		require.ErrorIs(t, err, ErrBadOutput, out)
		require.ErrorIs(t, err, ErrFailed, out)
	}
}
