// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistcli

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestListAndShow covers listing the playlists, with none yet and then with one, and showing a
// playlist's entries with their positions from 1, their lengths, and why the ones that cannot
// play cannot: a server song whose account gofi does not have reads source removed, and a file
// that is not there reads missing.
func TestListAndShow(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, List(ctx, &out, readOnly(t, data)))
	assert.Equal(t, "No playlists yet. Create one with gofi playlist create.\n", out.String())

	moved := playback.Item{Source: "local", Ref: "/nowhere/gone.flac", Title: "Gone", Duration: 0}
	saveQueue(t, data, 0, song("Angel"), moved)

	require.NoError(t, Create(ctx, &out, data, "Mix"))
	require.NoError(t, Add(ctx, &out, data, "Mix", playlists.PickQueue))

	out.Reset()

	sess := readOnly(t, data)
	require.NoError(t, List(ctx, &out, sess))
	assert.Equal(t, "Mix  2 tracks  3:05  updated "+time.Now().Format(time.DateOnly)+"\n", out.String())

	out.Reset()
	require.NoError(t, Show(ctx, &out, sess, "mix"))
	assert.Equal(t, "Mix: 2 tracks, 3:05, 2 unavailable\n"+
		"1  Angel  Massive Attack  Mezzanine  3:05  source removed\n"+
		"2  Gone                              -     missing\n", out.String())

	require.ErrorIs(t, Show(ctx, &out, sess, "Other"), playlists.ErrNoPlaylist)
}

// TestShowEmpty covers showing a playlist with no entries, which writes only its summary.
func TestShowEmpty(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, Create(ctx, &out, data, "Empty"))

	out.Reset()
	require.NoError(t, Show(ctx, &out, readOnly(t, data), "Empty"))
	assert.Equal(t, "Empty: 0 tracks, -\n", out.String())
}

// TestClock covers the lengths the lists show, under and over an hour, and an unknown one.
func TestClock(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "3:05", clock(3*time.Minute+5*time.Second))
	assert.Equal(t, "1:02:03", clock(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "-", clock(0))
}

// TestListFails covers a list that cannot be written, which fails.
func TestListFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, Create(ctx, &out, data, "Mix"))

	sess := readOnly(t, data)
	require.ErrorIs(t, List(ctx, failingWriter{}, sess), errFull)
	require.ErrorIs(t, Show(ctx, failingWriter{}, sess, "Mix"), errFull)
}
