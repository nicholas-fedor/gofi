// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// trackRow returns the row of a local track with a title.
//
// Parameters:
//   - title: the track's title.
//
// Returns:
//   - view.Row: the row.
func trackRow(title string) view.Row {
	row := view.RowOf(favorites.KindTrack)
	row.Track = catalog.Track{Source: source.LocalKey, Ref: "/music/" + title + ".flac", Title: title}

	return row
}

// TestOpenRows covers opening the menu on several rows, such as the tracks the user picked. Their
// tracks join in their order, a station and a station Browse found add nothing among them, and the
// outcome counts the tracks. No rows open nothing.
func TestOpenRows(t *testing.T) {
	t.Parallel()

	lib := addToLibrary()
	addTo := newMenu(t, lib)

	assert.Nil(t, addTo.Open(nil))

	station := view.RowOf(favorites.KindStation)
	found := view.RowOf(favorites.KindStation)
	found.Found = &directory.Station{UUID: "u", Name: "dublab", URL: "https://dublab.example/live"}

	rows := []view.Row{trackRow("Teardrop"), station, found, trackRow("Angel")}

	listed, ok := addTo.Open(rows)().(listedMsg)
	require.True(t, ok)
	addTo.show(&listed)

	msg, ok := addTo.add("Late Night", addTo.adding)().(addedMsg)
	require.True(t, ok)
	assert.Equal(t, "2 tracks", msg.Body)
	require.Len(t, lib.Added["Late Night"], 2)
	assert.Equal(t, []string{"Teardrop", "Angel"}, []string{
		lib.Added["Late Night"][0].Title, lib.Added["Late Night"][1].Title,
	})

	request, ok := addTo.rowsRequest([]view.Row{station, found})
	assert.False(t, ok, "no row adds anything")
	assert.Nil(t, request.Load)

	_, ok = addTo.rowsRequest([]view.Row{found})
	assert.False(t, ok, "a station Browse found adds nothing")

	one, ok := addTo.rowsRequest([]view.Row{trackRow("Angel")})
	require.True(t, ok)

	items, err := one.Load(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []queue.Item{{Source: source.LocalKey, Ref: "/music/Angel.flac", Title: "Angel"}}, items)
}

// TestSharedSource covers the source that requests share, and none when they come from several.
func TestSharedSource(t *testing.T) {
	t.Parallel()

	navidrome := addRequest{Source: "subsonic:3"}
	local := addRequest{Source: source.LocalKey}

	assert.Equal(t, "subsonic:3", sharedSource([]addRequest{navidrome, navidrome}))
	assert.Empty(t, sharedSource([]addRequest{navidrome, local}))
	assert.Equal(t, source.LocalKey, sharedSource([]addRequest{local}))
}
