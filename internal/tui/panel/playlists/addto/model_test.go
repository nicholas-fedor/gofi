// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto/mocks"
)

// errRefused is the failure the tests give a library.
var errRefused = errors.New("refused")

// addToLibrary returns gofi's own playlists as the Add to playlist menu lists them: Late Night and
// Road Trip 2026.
func addToLibrary() *playliststest.PlaylistLibrary {
	return &playliststest.PlaylistLibrary{Listed: []playlists.Playlist{{Name: "Late Night"}, {Name: "Road Trip 2026"}}}
}

// itemsRequest returns the request that adds items, under a title and an artist.
func itemsRequest(title, artist string, album bool, items ...queue.Item) addRequest {
	return addRequest{
		Load:  func(context.Context) ([]queue.Item, error) { return items, nil },
		Title: title, Artist: artist, Album: album,
	}
}

// shownMenu returns the menu open on gofi's own playlists for a request, as the caller shows it
// once they list.
func shownMenu(t *testing.T, lib *playliststest.PlaylistLibrary, request addRequest) *Menu {
	t.Helper()

	addTo := newMenu(t, lib)

	listed, ok := addTo.ask(request)().(listedMsg)
	require.True(t, ok)
	addTo.show(&listed)
	require.True(t, addTo.Showing())

	return addTo
}

// newMenu returns the menu, closed, over gofi's own playlists in lib, with its work run at once.
func newMenu(t *testing.T, lib Library) *Menu {
	t.Helper()

	return New(Deps{
		Library: lib, Run: designtest.Run(t), Sources: nil, Toasts: nil, Log: nil, Changed: nil, Covered: nil,
	})
}

// TestAsk covers listing gofi's own playlists for a request in the default order, which the menu
// opens on.
//
// It covers the failure to list them, and nothing while gofi keeps no playlists.
func TestAsk(t *testing.T) {
	t.Parallel()

	lib := addToLibrary()
	addTo := newMenu(t, lib)
	assert.False(t, addTo.Showing())

	msg, ok := addTo.ask(itemsRequest("Angel", "Massive Attack", false))().(listedMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, []string{"Late Night", "Road Trip 2026"}, msg.Names)
	assert.Equal(t, "Angel", msg.Request.Title)
	assert.Equal(t, []catalog.PlaylistSort{playlists.DefaultSort}, lib.Orders, "in the default order")

	lib.Err = errRefused

	msg, ok = addTo.ask(itemsRequest("Angel", "Massive Attack", false))().(listedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errRefused)
	assert.Nil(t, msg.Names)

	none := newMenu(t, nil)
	assert.Nil(t, none.ask(itemsRequest("Angel", "", false)))
	assert.Nil(t, none.add("Late Night", itemsRequest("Angel", "", false)))
}

// TestAddToKeys covers the keys of the open menu.
//
// The movement keys move the cursor among the playlists and the row that creates one. Esc and the
// menu's keys close it, and the quit keys quit. Other keys wait for the menu to close.
func TestAddToKeys(t *testing.T) {
	t.Parallel()

	addTo := shownMenu(t, addToLibrary(), itemsRequest("Angel", "Massive Attack", false))
	assert.Equal(t, "Angel", addTo.adding.Title)
	assert.Equal(t, 0, addTo.cursor)

	assert.Nil(t, addTo.Key(keymap.Down))
	assert.Nil(t, addTo.Key("j"))
	assert.Equal(t, 2, addTo.cursor, "the row that creates a playlist follows the playlists")

	assert.Nil(t, addTo.Key("k"))
	assert.Nil(t, addTo.Key(keymap.Up))
	assert.Equal(t, 0, addTo.cursor)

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
//
// The outcome says so with the track's title and artist. For an album, it says how many of the
// album's tracks joined.
func TestAddToPlaylist(t *testing.T) {
	t.Parallel()

	lib := addToLibrary()
	angel := queue.Item{Source: "local", Ref: "/music/Angel.flac", Title: "Angel"}
	addTo := shownMenu(t, lib, itemsRequest("Angel", "Massive Attack", false, angel))

	assert.Nil(t, addTo.Key(keymap.Down))

	msg, ok := addTo.Key(keymap.Enter)().(addedMsg)
	require.True(t, ok)
	assert.Equal(t, addedMsg{Err: nil, Name: "Road Trip 2026", Body: "Angel · Massive Attack"}, msg)
	assert.False(t, addTo.Showing())
	assert.Equal(t, map[string][]queue.Item{"Road Trip 2026": {angel}}, lib.Added)

	album := itemsRequest("Dummy", "Portishead", true, make([]queue.Item, 11)...)

	msg, ok = addTo.add("Late Night", album)().(addedMsg)
	require.True(t, ok)
	assert.Equal(t, "Dummy · 11 tracks", msg.Body)
}

// TestAddToNewPlaylist covers picking the row that creates a playlist. The pick requests the New
// playlist dialog with the step that follows it, which adds the request to the playlist the dialog
// creates.
func TestAddToNewPlaylist(t *testing.T) {
	t.Parallel()

	addTo := shownMenu(t, addToLibrary(), itemsRequest("Angel", "Massive Attack", false))

	cmd, took := addTo.Click(menuItemZone{index: 2})
	require.True(t, took)
	require.NotNil(t, cmd)

	msg, ok := cmd().(ask.NewPlaylistMsg)
	require.True(t, ok)
	require.NotNil(t, msg.Then)
	assert.False(t, addTo.Showing())

	added, ok := msg.Then("Late Night")().(addedMsg)
	require.True(t, ok)
	assert.Equal(t, "Late Night", added.Name, "the new playlist takes the track")
}

// TestAddFails covers an add that does not go through, when the items do not load and when the
// playlist does not take them. The outcome has the failure of each.
func TestAddFails(t *testing.T) {
	t.Parallel()

	lib := addToLibrary()
	addTo := newMenu(t, lib)
	failing := addRequest{
		Load:  func(context.Context) ([]queue.Item, error) { return nil, errRefused },
		Title: "Mezzanine", Artist: "", Album: true,
	}

	msg, ok := addTo.add("Late Night", failing)().(addedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errRefused)
	assert.Equal(t, "Late Night", msg.Name)

	lib.Err = playlists.ErrNoPlaylist

	msg, ok = addTo.add("Nowhere", itemsRequest("Angel", "Massive Attack", false))().(addedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, playlists.ErrNoPlaylist)
	assert.Empty(t, msg.Body)
}

// TestLandListed covers the playlists landing for the menu.
//
// Playlists that do not list show the failure's toast. Playlists that list while another menu or a
// dialog covers the screen open nothing. Enter in a menu that has no library adds nothing.
func TestLandListed(t *testing.T) {
	t.Parallel()

	toasts := mocks.NewMockNotifier(t)
	log := zerolog.Nop()
	covered := false
	addTo := New(Deps{
		Library: nil, Run: designtest.Run(t), Sources: nil, Toasts: toasts, Log: &log, Changed: nil,
		Covered: func() bool { return covered },
	})

	toasts.EXPECT().Push(ask.Error, toastAddFailedTitle, ask.LogBody).Return(nil).Once()

	_, took := addTo.Land(listedMsg{Err: errRefused, Request: addRequest{}, Names: nil})
	require.True(t, took)
	assert.False(t, addTo.Showing(), "playlists that do not list open nothing")

	request := itemsRequest("Mezzanine", "", true)
	covered = true

	_, took = addTo.Land(listedMsg{Err: nil, Request: request, Names: []string{"A"}})
	require.True(t, took)
	assert.False(t, addTo.Showing(), "the menu opens over no other menu")

	covered = false

	_, took = addTo.Land(listedMsg{Err: nil, Request: request, Names: []string{"Late Night"}})
	require.True(t, took)
	require.True(t, addTo.Showing())
	assert.Nil(t, addTo.Key(keymap.Enter), "a menu over no library adds nothing")
}
