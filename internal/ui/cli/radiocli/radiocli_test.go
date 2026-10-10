// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/stations"
)

// openSession opens a session in a fresh data directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *session.Session: the session.
func openSession(t *testing.T) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	return sess
}

// noDetails is what a user who gives no details says about a station.
var noDetails = stations.Details{Genre: "", Country: ""}

// TestRadioCommands covers adding with and without details, importing with a duplicate
// skipped, listing with the details given or reported, and removing stations.
func TestRadioCommands(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, List(ctx, &out, sess))
	assert.Contains(t, out.String(), "No stations yet")

	out.Reset()
	require.NoError(t, Add(ctx, &out, sess, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3",
		stations.Details{Genre: "Ambient / downtempo", Country: "us"}))
	assert.Equal(t, "Added Groove Salad.\n", out.String())

	require.NoError(t, Add(ctx, &out, sess, "Paradise", "https://radio.example/flac", noDetails))

	playlist := filepath.Join(t.TempDir(), "radio.m3u")
	require.NoError(t, os.WriteFile(playlist, []byte("#EXTM3U\n"+
		"#EXTINF:-1,Groove Salad\nhttps://ice.somafm.com/groovesalad-256-mp3\n"+
		"#EXTINF:-1,Drone Zone\nhttps://ice.somafm.com/dronezone-128-mp3\n"), 0o600))

	out.Reset()
	require.NoError(t, Import(ctx, &out, sess, playlist))
	assert.Equal(t, "Added 1 stations, skipped 1 already added.\n", out.String())

	require.NoError(t, stations.Fill(ctx, sess.Store, "https://ice.somafm.com/groovesalad-128-mp3", playback.Stream{
		Name: "", Genre: "Chill", Description: "", Variable: false, ICY: true,
		Format: playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
	}))
	require.NoError(t, stations.Fill(ctx, sess.Store, "https://radio.example/flac", playback.Stream{
		Name: "", Genre: "", Description: "", Variable: true, ICY: false,
		Format: playback.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 900},
	}))

	out.Reset()
	require.NoError(t, List(ctx, &out, sess))

	row := "%-14s%-21s%-6s%-11s%-4s%s\n"
	assert.Equal(t, fmt.Sprintf(row, "Drone Zone", "", "", "", "", "https://ice.somafm.com/dronezone-128-mp3")+
		fmt.Sprintf(row, "Groove Salad", "Ambient / downtempo", "MP3", "128 kbps", "US",
			"https://ice.somafm.com/groovesalad-128-mp3")+
		fmt.Sprintf(row, "Paradise", "", "FLAC", "~900 kbps", "", "https://radio.example/flac"), out.String())

	out.Reset()
	require.NoError(t, Remove(ctx, &out, sess, "Drone Zone"))
	assert.Equal(t, "Removed Drone Zone.\n", out.String())
}

// TestRadioRefusals covers a duplicate, a missing station, a missing playlist and one without
// streams.
func TestRadioRefusals(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, Add(ctx, &out, sess, "a", "http://radio.example/a", noDetails))
	require.ErrorIs(t, Add(ctx, &out, sess, "a", "http://radio.example/a", noDetails), stations.ErrExists)
	require.ErrorIs(t, Add(ctx, &out, sess, "b", "http://radio.example/b",
		stations.Details{Genre: "", Country: "USA"}), stations.ErrBadCountry)
	require.ErrorIs(t, Remove(ctx, &out, sess, "nope"), stations.ErrNoStation)
	require.ErrorIs(t, Import(ctx, &out, sess, filepath.Join(t.TempDir(), "missing.m3u")), os.ErrNotExist)

	empty := filepath.Join(t.TempDir(), "empty.m3u")
	require.NoError(t, os.WriteFile(empty, []byte("#EXTM3U\n"), 0o600))
	require.ErrorIs(t, Import(ctx, &out, sess, empty), stations.ErrNoEntries)

	bad := filepath.Join(t.TempDir(), "bad.m3u")
	require.NoError(t, os.WriteFile(bad, []byte("#EXTINF:-1,\nhttp://radio.example/x\n"), 0o600))
	require.NoError(t, sess.Close())
	require.Error(t, Import(ctx, &out, sess, bad))
}
