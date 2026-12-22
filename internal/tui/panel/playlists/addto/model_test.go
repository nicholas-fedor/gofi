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

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto/mocks"
)

// errRefused is the failure the tests give a library.
var errRefused = errors.New("refused")

// addToLibrary returns gofi's own playlists as the Add to playlist menu lists them, which are Late
// Night and Road Trip 2026.
//
// Returns:
//   - *playliststest.PlaylistLibrary: the playlists.
func addToLibrary() *playliststest.PlaylistLibrary {
	return &playliststest.PlaylistLibrary{Listed: []playlists.Playlist{{Name: "Late Night"}, {Name: "Road Trip 2026"}}}
}

// itemsRequest returns the request that adds items, under a title and an artist.
//
// Parameters:
//   - title: the title.
//   - artist: the artist.
//   - album: whether the items are an album.
//   - items: the items to add.
//
// Returns:
//   - addRequest: the request.
func itemsRequest(title, artist string, album bool, items ...queue.Item) addRequest {
	return addRequest{
		Load:  func(context.Context) ([]queue.Item, error) { return items, nil },
		Title: title, Artist: artist, Album: album,
	}
}

// shownMenu returns the menu open on gofi's own playlists for a request.
//
// Parameters:
//   - t: the test.
//   - lib: the playlists the menu lists.
//   - request: what the menu adds.
//
// Returns:
//   - *Menu: the menu.
func shownMenu(t *testing.T, lib *playliststest.PlaylistLibrary, request addRequest) *Menu {
	t.Helper()

	addTo := newMenu(t, lib)

	listed, ok := addTo.ask(request)().(listedMsg)
	require.True(t, ok)
	addTo.show(&listed)
	require.True(t, addTo.Showing())

	return addTo
}

// newMenu returns the menu, closed, over gofi's own playlists in lib, with its work run at once,
// and with no source.
//
// Parameters:
//   - t: the test.
//   - lib: the playlists the menu lists.
//
// Returns:
//   - *Menu: the menu.
func newMenu(t *testing.T, lib Library) *Menu {
	t.Helper()

	return New(Deps{
		Library: lib, Run: designtest.Run(t), Sources: noSources, Toasts: nil, Log: nil, Changed: nil, Covered: nil,
	})
}

// noSources finds no source.
//
// Returns:
//   - source.Connection: the zero connection.
//   - bool: false.
func noSources(string) (source.Connection, bool) {
	return source.Connection{}, false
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

	toasts.EXPECT().Fail(errRefused, toastAddFailedTitle).Return(nil).Once()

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
