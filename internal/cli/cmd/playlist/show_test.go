// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestShow covers showing a playlist's entries with their positions from 1 and their lengths.
//
// It also covers why the ones that cannot play cannot. A server song whose account gofi does not
// have reads source removed, and a file that is not there reads missing. A name nothing has is
// refused, and a list that cannot be written fails.
func TestShow(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	moved := queue.Item{Source: "local", Ref: "/nowhere/gone.flac", Title: "Gone", Duration: 0}
	saveQueue(t, data, 0, song("Angel"), moved)

	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Mix", queue.PickQueue))

	out.Reset()

	sess := readOnly(t, data)
	require.NoError(t, showPlaylist(ctx, &out, sess, "mix"))
	assert.Equal(t, "Mix: 2 tracks, 3:05, 2 unavailable\n"+
		"1  Angel  Massive Attack  Mezzanine  3:05  source removed\n"+
		"2  Gone                              -     missing\n", out.String())

	require.ErrorIs(t, showPlaylist(ctx, &out, sess, "Other"), playlists.ErrNoPlaylist)
	require.ErrorIs(t, showPlaylist(ctx, failingWriter{}, sess, "Mix"), errFull)
}

// TestShowEmpty covers showing a playlist with no entries, which writes only its summary.
func TestShowEmpty(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, createPlaylist(ctx, &out, data, "Empty"))

	out.Reset()
	require.NoError(t, showPlaylist(ctx, &out, readOnly(t, data), "Empty"))
	assert.Equal(t, "Empty: 0 tracks, -\n", out.String())
}
