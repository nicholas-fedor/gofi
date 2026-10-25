// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	radioflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/radio"
)

// TestListStations covers an empty list, and the stations listed by name with the details the
// user gave or the streams reported, a varying bitrate marked, and the rest left blank.
func TestListStations(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()

	assert.Equal(t, "No stations yet. Add one with gofi radio add.\n", listed(t, data))

	var out bytes.Buffer

	require.NoError(t, addStation(ctx, &out, data, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3",
		&radioflags.AddFlags{Genre: "Ambient / downtempo", Country: "us"}))
	require.NoError(t, addStation(ctx, &out, data, "Paradise", "https://radio.example/flac", &radioflags.AddFlags{}))
	require.NoError(t, addStation(ctx, &out, data, "Drone Zone", "https://ice.somafm.com/dronezone-128-mp3",
		&radioflags.AddFlags{}))

	sess := openSession(t, data)
	require.NoError(t, stations.Fill(ctx, sess.Store, "https://ice.somafm.com/groovesalad-128-mp3", playback.Stream{
		Name: "", Genre: "Chill", Description: "", Variable: false, ICY: true,
		Format: media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
	}))
	require.NoError(t, stations.Fill(ctx, sess.Store, "https://radio.example/flac", playback.Stream{
		Name: "", Genre: "", Description: "", Variable: true, ICY: false,
		Format: media.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 900},
	}))
	require.NoError(t, sess.Close())

	row := "%-14s%-21s%-6s%-11s%-4s%s\n"
	assert.Equal(t, fmt.Sprintf(row, "Drone Zone", "", "", "", "", "https://ice.somafm.com/dronezone-128-mp3")+
		fmt.Sprintf(row, "Groove Salad", "Ambient / downtempo", "MP3", "128 kbps", "US",
			"https://ice.somafm.com/groovesalad-128-mp3")+
		fmt.Sprintf(row, "Paradise", "", "FLAC", "~900 kbps", "", "https://radio.example/flac"), listed(t, data))
}

// TestListStationsClosed covers the list failing once the session's database is closed.
func TestListStationsClosed(t *testing.T) {
	t.Parallel()

	sess := openSession(t, t.TempDir())
	require.NoError(t, sess.Close())

	require.Error(t, listStations(t.Context(), &bytes.Buffer{}, sess))
}
