// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// addToLibrary returns gofi's own playlists as the Add to playlist menu lists them: Late Night and
// Road Trip 2026.
func addToLibrary() *playliststest.PlaylistLibrary {
	return &playliststest.PlaylistLibrary{Listed: []playlists.Playlist{{Name: "Late Night"}, {Name: "Road Trip 2026"}}}
}

// itemsRequest returns the request that adds items, under a title and an artist.
func itemsRequest(title, artist string, album bool, items ...queue.Item) AddRequest {
	return AddRequest{
		Load:  func(context.Context) ([]queue.Item, error) { return items, nil },
		Title: title, Artist: artist, Album: album,
	}
}

// shownMenu returns the menu open on gofi's own playlists for a request, as the caller shows it
// once they list.
func shownMenu(t *testing.T, lib *playliststest.PlaylistLibrary, request AddRequest) *AddTo {
	t.Helper()

	addTo := NewAddTo(lib, designtest.Run(t))

	listed, ok := addTo.Ask(request)().(ListedMsg)
	require.True(t, ok)
	addTo.Show(&listed)
	require.True(t, addTo.Showing())

	return &addTo
}

// TestAsk covers listing gofi's own playlists for a request, which the menu opens on. It covers
// the failure to list them, and nothing while gofi keeps no playlists.
func TestAsk(t *testing.T) {
	t.Parallel()

	lib := addToLibrary()
	addTo := NewAddTo(lib, designtest.Run(t))
	assert.False(t, addTo.Showing())

	msg, ok := addTo.Ask(itemsRequest("Angel", "Massive Attack", false))().(ListedMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, []string{"Late Night", "Road Trip 2026"}, msg.Names)
	assert.Equal(t, "Angel", msg.Request.Title)

	lib.Err = errRefused

	msg, ok = addTo.Ask(itemsRequest("Angel", "Massive Attack", false))().(ListedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errRefused)
	assert.Nil(t, msg.Names)

	none := NewAddTo(nil, designtest.Run(t))
	assert.Nil(t, none.Ask(itemsRequest("Angel", "", false)))
	assert.Nil(t, none.Add("Late Night", itemsRequest("Angel", "", false)))
}

// TestAddToKeys covers the keys of the open menu. The movement keys move the cursor among the
// playlists and the row that creates one. Esc and the menu's keys close it, and the quit keys
// quit. Other keys wait for the menu to close.
func TestAddToKeys(t *testing.T) {
	t.Parallel()

	addTo := shownMenu(t, addToLibrary(), itemsRequest("Angel", "Massive Attack", false))
	assert.Equal(t, "Angel", addTo.Request().Title)
	assert.Equal(t, 0, addTo.Cursor())

	assert.Nil(t, addTo.Key(keymap.Down))
	assert.Nil(t, addTo.Key("j"))
	assert.Equal(t, 2, addTo.Cursor(), "the row that creates a playlist follows the playlists")

	assert.Nil(t, addTo.Key("k"))
	assert.Nil(t, addTo.Key(keymap.Up))
	assert.Equal(t, 0, addTo.Cursor())

	assert.Nil(t, addTo.Key("x"))
	assert.True(t, addTo.Showing(), "other keys wait for the menu to close")

	for _, key := range []string{"q", keymap.Quit} {
		cmd := addTo.Key(key)
		require.NotNil(t, cmd, key)
		assert.Equal(t, tea.QuitMsg{}, cmd(), key)
	}

	for _, key := range []string{keymap.Esc, keymap.AddTo, keymap.AddToShift} {
		addTo.open = true

		assert.Nil(t, addTo.Key(key), key)
		assert.False(t, addTo.Showing(), key)
	}

	addTo.open = true
	addTo.Close()
	assert.False(t, addTo.Showing())
}

// TestAddToPlaylist covers enter on a playlist, which closes the menu and adds the track to it.
// The outcome says so with the track's title and artist. For an album, it says how many of the
// album's tracks joined.
func TestAddToPlaylist(t *testing.T) {
	t.Parallel()

	lib := addToLibrary()
	angel := queue.Item{Source: "local", Ref: "/music/Angel.flac", Title: "Angel"}
	addTo := shownMenu(t, lib, itemsRequest("Angel", "Massive Attack", false, angel))

	assert.Nil(t, addTo.Key(keymap.Down))

	msg, ok := addTo.Key(keymap.Enter)().(AddedMsg)
	require.True(t, ok)
	assert.Equal(t, AddedMsg{Err: nil, Name: "Road Trip 2026", Body: "Angel · Massive Attack"}, msg)
	assert.False(t, addTo.Showing())
	assert.Equal(t, map[string][]queue.Item{"Road Trip 2026": {angel}}, lib.Added)

	album := itemsRequest("Dummy", "Portishead", true, make([]queue.Item, 11)...)

	msg, ok = addTo.Add("Late Night", album)().(AddedMsg)
	require.True(t, ok)
	assert.Equal(t, "Dummy · 11 tracks", msg.Body)
}

// TestAddToNewPlaylist covers picking the row that creates a playlist, which asks for the New
// playlist dialog with what follows it: the add of the request, so the playlist it creates takes
// the track.
func TestAddToNewPlaylist(t *testing.T) {
	t.Parallel()

	addTo := shownMenu(t, addToLibrary(), itemsRequest("Angel", "Massive Attack", false))

	cmd := addTo.Pick(2)
	require.NotNil(t, cmd)

	msg, ok := cmd().(ask.NewPlaylistMsg)
	require.True(t, ok)
	require.NotNil(t, msg.Then)
	assert.False(t, addTo.Showing())

	added, ok := msg.Then("Late Night")().(AddedMsg)
	require.True(t, ok)
	assert.Equal(t, "Late Night", added.Name, "the new playlist takes the track")
}

// TestAddFails covers an add that does not go through: the items that do not load, and the
// playlist that does not take them, each of which the outcome carries.
func TestAddFails(t *testing.T) {
	t.Parallel()

	lib := addToLibrary()
	addTo := NewAddTo(lib, designtest.Run(t))
	failing := AddRequest{
		Load:  func(context.Context) ([]queue.Item, error) { return nil, errRefused },
		Title: "Mezzanine", Artist: "", Album: true,
	}

	msg, ok := addTo.Add("Late Night", failing)().(AddedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errRefused)
	assert.Equal(t, "Late Night", msg.Name)

	lib.Err = playlists.ErrNoPlaylist

	msg, ok = addTo.Add("Nowhere", itemsRequest("Angel", "Massive Attack", false))().(AddedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, playlists.ErrNoPlaylist)
	assert.Empty(t, msg.Body)
}
