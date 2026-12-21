// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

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
// playlist does not take them, with the failure of each in the outcome.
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

// serverMenu returns the menu over gofi's own playlists in lib, or none, and a Navidrome server
// whose 11 playlists of the boards list and take changes through editor.
//
// Parameters:
//   - t: the test.
//   - lib: gofi's own playlists, or nil.
//   - editor: the server's editor.
//
// Returns:
//   - *Menu: the menu, closed.
func serverMenu(t *testing.T, lib Library, editor *playliststest.PlaylistEditor) *Menu {
	t.Helper()

	server := source.Connection{
		Lists: &playliststest.PlaylistLister{Listing: playliststest.ServerPlaylistRows()}, Editor: editor,
		Key: designtest.ServerKey, Name: "Navidrome",
	}

	return New(Deps{
		Library: lib, Run: designtest.Run(t),
		Sources: func(key string) (source.Connection, bool) { return server, key == server.Key },
		Toasts:  nil, Log: nil, Changed: nil, Covered: nil,
	})
}

// serverTracks returns a request for two of the Navidrome server's tracks.
//
// Returns:
//   - addRequest: the request.
func serverTracks() addRequest {
	request := itemsRequest("", "", false,
		queue.Item{Source: designtest.ServerKey, Ref: "s1", Title: "Angel"},
		queue.Item{Source: designtest.ServerKey, Ref: "s2", Title: "Roads"},
	)
	request.Source, request.Several = designtest.ServerKey, true

	return request
}

// TestServerSection covers the menu of tracks from a server that changes its playlists.
//
// Its playlists whose entries the user can change list after gofi's own and then the rows that
// create one of gofi's own and one on the server. Enter adds the tracks to a server playlist, or
// asks for the New playlist dialog that creates one on the server with them.
func TestServerSection(t *testing.T) {
	t.Parallel()

	editor := &playliststest.PlaylistEditor{Err: nil, Edits: nil}
	addTo := serverMenu(t, addToLibrary(), editor)

	listed, ok := addTo.ask(serverTracks())().(listedMsg)
	require.True(t, ok)
	require.NoError(t, listed.Err)
	assert.Equal(t, "Navidrome", listed.Server)

	titles := make([]string, 0, len(listed.Lists))
	for i := range listed.Lists {
		titles = append(titles, listed.Lists[i].Title)
	}

	assert.Equal(t, []string{
		"Trip Hop Essentials", "Late Night", "Focus", "Bristol Sound", "Warp Classics", "Rainy Day",
	}, titles, "read-only playlists are left out")

	addTo.show(&listed)

	kinds := make([]entryKind, 0, len(addTo.entries))
	for i := range addTo.entries {
		kinds = append(kinds, addTo.entries[i].kind)
	}

	assert.Equal(t, []entryKind{
		addOwn, addOwn, addServer, addServer, addServer, addServer, addServer, addServer, newOwn, newServer,
	}, kinds)
	assert.Equal(t, "+ New on Navidrome", addTo.entries[len(addTo.entries)-1].name)

	addTo.cursor = 2
	msg, ok := addTo.Key(keymap.Enter)().(addedMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, "Trip Hop Essentials", msg.Name)
	assert.Equal(t, "2 tracks", msg.Body)

	addTo.open, addTo.cursor = true, len(addTo.entries)-1
	asked, ok := addTo.Key(keymap.Enter)().(ask.NewPlaylistMsg)
	require.True(t, ok)
	require.NotNil(t, asked.Create, "the dialog creates the playlist on the server")
	require.NoError(t, asked.Create(t.Context(), "Road"))

	made, ok := asked.Then("Road")().(addedMsg)
	require.True(t, ok)
	assert.Equal(t, addedMsg{Err: nil, Name: "Road", Body: "2 tracks"}, made)

	trip := playliststest.ServerPlaylistRows()[0]
	assert.Equal(t, []string{"add " + trip.Ref + " s1,s2", "create Road s1,s2"}, editor.Edits)
}

// TestServerSectionRules covers when the menu lists a server's playlists. Tracks from several
// sources list none, and a server that refuses the add reports it. With no playlists of gofi's own,
// the server's still open the menu, without the row that creates one of gofi's own.
func TestServerSectionRules(t *testing.T) {
	t.Parallel()

	editor := &playliststest.PlaylistEditor{Err: nil, Edits: nil}

	mixed := serverTracks()
	mixed.Source = ""

	listed, ok := serverMenu(t, addToLibrary(), editor).ask(mixed)().(listedMsg)
	require.True(t, ok)
	assert.Empty(t, listed.Lists, "tracks from several sources go in gofi's playlists alone")
	assert.Nil(t, listed.Editor)

	alone := serverMenu(t, nil, editor)

	listed, ok = alone.ask(serverTracks())().(listedMsg)
	require.True(t, ok)
	alone.show(&listed)
	assert.Equal(t, addServer, alone.entries[0].kind)
	assert.Equal(t, newServer, alone.entries[len(alone.entries)-1].kind)
	assert.NotContains(t, alone.entries, entry{name: NewPlaylistCopy, ref: "", kind: newOwn})

	editor.Err = errRefused

	msg, ok := alone.Key(keymap.Enter)().(addedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errRefused)
}
