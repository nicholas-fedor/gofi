// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistcli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
)

// answer returns a confirmation that gives a fixed answer and records the question.
//
// Parameters:
//   - yes: the answer.
//   - asked: receives the question.
//
// Returns:
//   - Confirm: the confirmation.
func answer(yes bool, asked *string) Confirm {
	return func(question string) (bool, error) {
		*asked = question

		return yes, nil
	}
}

// TestDelete covers deleting a playlist: the question names it and its size, no keeps it, and
// yes deletes it, alone and through a running gofi.
func TestDelete(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var (
		out   bytes.Buffer
		asked string
	)

	saveQueue(t, data, 0, song("A"))
	require.NoError(t, Create(ctx, &out, data, "Mix"))
	require.NoError(t, Add(ctx, &out, data, "Mix", playlists.PickCurrent))
	require.NoError(t, Create(ctx, &out, data, "Other"))

	out.Reset()
	require.NoError(t, Delete(ctx, &out, data, "mix", answer(false, &asked)))
	assert.Equal(t, "Delete Mix and its 1 track? [y/N] ", asked)
	assert.Equal(t, "Kept Mix.\n", out.String())

	out.Reset()
	require.NoError(t, Delete(ctx, &out, data, "mix", Yes))
	assert.Equal(t, "Deleted Mix.\n", out.String())

	require.ErrorIs(t, Delete(ctx, &out, data, "mix", Yes), playlists.ErrNoPlaylist)

	ipctest.ServePlaylists(t, data, ipcmocks.NewMockKeeper(t), ipcmocks.NewMockController(t))

	out.Reset()
	require.NoError(t, Delete(ctx, &out, data, "Other", Yes))
	assert.Equal(t, "Deleted Other.\n", out.String())
}

// TestTerminalConfirm covers asking without a terminal, which refuses rather than read an
// answer, and refuses the delete before anything is deleted.
func TestTerminalConfirm(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, Create(ctx, &out, data, "Mix"))

	piped, err := os.Create(filepath.Join(t.TempDir(), "answers"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = piped.Close() })

	var asked bytes.Buffer

	err = Delete(ctx, &out, data, "Mix", TerminalConfirm(piped, &asked))
	require.ErrorIs(t, err, ErrNeedsYes)
	assert.Empty(t, asked.String(), "nothing is asked without a terminal")

	_, err = playlists.NewLibrary(readOnly(t, data).Store).Find(ctx, "Mix")
	require.NoError(t, err, "the playlist stays")
}

// TestAsk covers reading an answer: y and yes in any case, with spaces around them, are yes, and
// anything else, or no answer at all, is no.
func TestAsk(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]bool{
		"y\n": true, " YES \n": true, "Yes": true, "n\n": false, "\n": false, "": false, "yeah\n": false,
	} {
		var out bytes.Buffer

		got, err := ask(strings.NewReader(input), &out, "Delete? ")
		require.NoError(t, err)
		assert.Equal(t, want, got, "%q", input)
		assert.Equal(t, "Delete? ", out.String())
	}

	_, err := ask(strings.NewReader("y\n"), failingWriter{}, "Delete? ")
	require.ErrorIs(t, err, errFull)
}
