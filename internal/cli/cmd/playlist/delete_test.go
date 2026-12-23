// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/confirm"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// answer returns a confirmation that gives a fixed answer and records the question.
//
// Parameters:
//   - yes: the answer.
//   - asked: receives the question.
//
// Returns:
//   - confirm.Func: the confirmation.
func answer(yes bool, asked *string) confirm.Func {
	return func(_ context.Context, question string) (bool, error) {
		*asked = question

		return yes, nil
	}
}

// TestDelete covers deleting a playlist. The question names it and its size. No keeps it, and yes
// deletes it, both alone and through a running gofi. A playlist that changed while the question
// waited is kept.
func TestDelete(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var (
		out   bytes.Buffer
		asked string
	)

	saveQueue(t, data, 0, song("A"))
	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Mix", queue.PickCurrent))
	require.NoError(t, createPlaylist(ctx, &out, data, "Other"))

	out.Reset()
	require.NoError(t, deletePlaylist(ctx, &out, data, "mix", answer(false, &asked)))
	assert.Equal(t, "Delete Mix and its 1 track? [y/N] ", asked)
	assert.Equal(t, "Kept Mix.\n", out.String())

	changing := func(context.Context, string) (bool, error) {
		return true, addToPlaylist(ctx, &out, data, "Mix", queue.PickCurrent)
	}
	require.ErrorIs(t, deletePlaylist(ctx, &out, data, "mix", changing), playlists.ErrChanged)

	out.Reset()
	require.NoError(t, deletePlaylist(ctx, &out, data, "mix", answer(true, &asked)))
	assert.Equal(t, "Deleted Mix.\n", out.String())

	require.ErrorIs(t, deletePlaylist(ctx, &out, data, "mix", answer(true, &asked)), playlists.ErrNoPlaylist)

	ipctest.ServePlaylists(t, data, remotemocks.NewMockController(t))

	out.Reset()
	require.NoError(t, deletePlaylist(ctx, &out, data, "Other", answer(true, &asked)))
	assert.Equal(t, "Deleted Other.\n", out.String())
}

// TestDeleteWithoutTerminal covers asking without a terminal, which refuses and names --yes rather
// than read an answer, and does so before anything is deleted.
func TestDeleteWithoutTerminal(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))

	piped, err := os.Create(filepath.Join(t.TempDir(), "answers"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = piped.Close() })

	var asked bytes.Buffer

	err = deletePlaylist(ctx, &out, data, "Mix", (&confirm.Flags{Yes: false}).Func(piped, &asked, errNeedsYes))
	require.ErrorIs(t, err, errNeedsYes)
	assert.Empty(t, asked.String(), "nothing is asked without a terminal")

	_, err = playlists.NewLibrary(readOnly(t, data).Store, queuetest.Empty, availability.New(readOnly(t, data).Store, os.Stat)).Find(ctx, "Mix")
	require.NoError(t, err, "the playlist stays")
}
