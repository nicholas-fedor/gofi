// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	gofilibrary "github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// boardBuild builds the whole TUI as a design board shows it, through the rig, at the board's size.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name, such as mini-37x5.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI, showing the board.
type boardBuild func(t *testing.T, board string, width, height int) *rig.Rig

// rigBoard returns how the rig builds a design board, chosen by its name, and whether the rig
// builds it.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether the rig builds the board.
func rigBoard(board string) (boardBuild, bool) {
	groups := []func(string) (boardBuild, bool){
		albumsBoards, libraryBoards, searchBoards, sourcesBoards, viewBoards, flowBoards, settingsBoards,
		listsBoards, ownBoards, favoredBoards, overlayBoards, streamingBoards, browseBoards, radioBoards,
	}

	for _, group := range groups {
		if build, ok := group(board); ok {
			return build, true
		}
	}

	switch {
	case strings.HasPrefix(board, "mini-"), strings.HasPrefix(board, "too-small-"):
		// The mini player and too small boards show the playback state alone.
		return shownBoard, true
	default:
		return nil, false
	}
}

// buildOf returns how the rig builds a design board, failing the test for a board it does not
// build.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build.
func buildOf(t *testing.T, board string) boardBuild {
	t.Helper()

	build, ok := rigBoard(board)
	require.True(t, ok, "the rig builds %s", board)

	return build
}

// drawn returns the frame a board's TUI draws with st in place of the board's playback state.
//
// It builds the TUI through build at a size, in a synctest bubble of its own.
//
// Parameters:
//   - t: the test.
//   - build: builds the board's TUI.
//   - board: the board's name.
//   - width: the window width.
//   - height: the window height.
//   - st: the playback state, or nil for the board's own.
//
// Returns:
//   - *canvas.Canvas: the frame.
func drawn(t *testing.T, build boardBuild, board string, width, height int, st *playback.State) *canvas.Canvas {
	t.Helper()

	var cv *canvas.Canvas

	synctest.Test(t, func(t *testing.T) {
		r := build(t, board, width, height)
		if st != nil {
			r.Send(live.StateMsg(*st))
		}

		cv = r.Screen().Frame()
	})

	return cv
}

// shownBoard builds the TUI over the sources the design boards list, at a board's size, showing the
// board's playback state.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name, which chooses its playback state.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func shownBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	return openBoard(t, board, width, height, designConfig(t, designSources()))
}

// designConfig returns what the TUI of a design board is built over.
//
// The TUI lists the sources. It keeps its settings, its index, an empty favorites library and an
// empty library of its own playlists in one session. With both libraries empty, every view offers
// the favorites toggle and the sidebar lists gofi's built-in lists. The session's data directory starts
// as a copy of the template [TestMain] makes, whose store is already migrated. The TUI reads the
// accounts of the Sources board and signs in through fakes of Subsonic, Jellyfin and Plex.
//
// Parameters:
//   - t: the test of the bubble.
//   - srcs: the sources the TUI lists.
//
// Returns:
//   - *rig.Config: the config.
func designConfig(t *testing.T, srcs []source.Connection) *rig.Config {
	t.Helper()

	data := t.TempDir()
	require.NoError(t, os.CopyFS(data, os.DirFS(templateData)))

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	return &rig.Config{
		Settings: nil, Options: nil, States: nil, Sources: srcs, Session: sess, Favorites: favorites.NewLibrary(sess.Store, queuetest.Empty, favorites.NewStoreChecker(sess.Store, os.Stat)),
		// gofi always has a playlists library of its own, which the sidebar's built-in lists open.
		Playlists: playlists.NewLibrary(sess.Store, queuetest.Empty, availability.New(sess.Store, os.Stat)),
		Accounts:  accountstest.BoardSourceAdmin(), SignIn: designSignIn(t), HoldTimers: false,
	}
}

// openBoard builds the TUI over a config at a board's size, with the clock at the time the design
// boards count from, and hands it the board's playback state.
//
// The TUI starts as the program starts it, and a toast it shows as it starts times out.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name, which chooses its playback state.
//   - width: the board's width.
//   - height: the board's height.
//   - cfg: what to build the TUI over.
//
// Returns:
//   - *rig.Rig: the TUI.
func openBoard(t *testing.T, board string, width, height int, cfg *rig.Config) *rig.Rig {
	t.Helper()

	time.Sleep(time.Until(library.BoardNow()))

	r := rig.New(t, cfg)
	r.Start()
	r.Size(width, height)
	r.Send(live.StateMsg(stateFor(board + ".txt")))

	return r
}

// designSignIn returns the sign-in of the design boards, whose kinds the drivers declare.
//
// Its fakes of Subsonic, Jellyfin and Plex sign in from memory. It has no SoundCloud or YouTube
// fake. Their fake services listen on the network, which a synctest bubble cannot wait on.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountstest.Accounts: the sign-in.
func designSignIn(t *testing.T) *accountstest.Accounts {
	t.Helper()

	return &accountstest.Accounts{
		Subsonic: accountstest.NewSubsonic(), Jellyfin: accountstest.NewJellyfin(t), Plex: accountstest.NewPlex(t),
		SoundCloud: nil, YouTube: nil,
	}
}

// localSorts returns the album orders of the local files as gofi lists them: the index's own, and
// Most played by the plays gofi counts.
//
// Returns:
//   - []catalog.AlbumSort: the orders.
func localSorts() []catalog.AlbumSort {
	local := index.NewConnection(nil)
	gofilibrary.CountPlays(&local, nil, catalog.DefaultArticles)

	return local.Sorts
}

// designSources returns the sources the design boards list, as the source menu boards show them:
//   - the local files, listing the albums of the Albums boards and counting 1,046.
//   - Jellyfin, not checked yet.
//   - Navidrome at its host, connected and listing 2,104 untitled albums.
//   - Plex, waiting to be signed in to.
//
// Returns:
//   - []source.Connection: the sources, in display order.
func designSources() []source.Connection {
	local := &library.AlbumsBrowser{
		Err: nil, ByArtist: nil, Listing: library.BoardAlbums(), Tracks: nil, Queries: nil, AlbumCtxErrs: nil,
		Refs: nil, TrackCtxErrs: nil, Total: library.AlbumsCount, FailFrom: 0, Counted: false,
	}

	return []source.Connection{
		designSource(local, source.LocalKey, localName, "", localSorts(), source.StatusConnected),
		designSource(&library.AlbumsBrowser{}, "jellyfin:1", "Jellyfin", "", catalog.AlbumSorts(), source.StatusUnchecked),
		designSource(
			rig.ListingBrowser(designtest.ServerKey, menuServerCount, menuServerCount), designtest.ServerKey,
			boardServerName, boardServerHost, catalog.AlbumSorts(), source.StatusConnected,
		),
		designSource(&library.AlbumsBrowser{}, boardPlexKey, "Plex", "", catalog.AlbumSorts(), source.StatusSignIn),
	}
}

// designSource returns a source of the design boards, in search, with the capabilities its browser
// has and a searcher that finds nothing. The local files return each track's Ref as its file.
//
// Parameters:
//   - browser: the source's browser.
//   - key: the source's key.
//   - name: its display name.
//   - host: its host, or "" for none.
//   - sorts: the orders it offers.
//   - status: its status.
//
// Returns:
//   - source.Connection: the source.
func designSource(
	browser source.Browser, key, name, host string, sorts []catalog.AlbumSort, status source.Status,
) source.Connection {
	conn := library.WithCapabilities(&source.Connection{
		Player: source.Player{}, Browser: browser, Artists: nil, Tracks: nil, Lists: nil, Editor: nil,
		Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}, Link: nil, Art: nil,
		Avail: nil, File: nil, Genres: nil, Decades: nil, Refresh: nil, Mirror: nil, Test: nil, Err: nil, Key: key, Name: name, Kind: "", Label: "",
		Host: host, Sorts: sorts, Status: status, InSearch: true, PlaylistsOnly: false,
	})

	// The local files return a track's Ref as its file and list their artists and tracks in every
	// order, as the real local files do.
	if key == source.LocalKey {
		conn.File = func(ref string) string { return ref }
		conn.ArtistSorts, conn.TrackSorts = catalog.ArtistSorts(), catalog.TrackSorts()
	}

	return conn
}

// withServer returns the design boards' sources with Navidrome listing from browser.
//
// Parameters:
//   - browser: Navidrome's browser.
//
// Returns:
//   - []source.Connection: the sources.
func withServer(browser source.Browser) []source.Connection {
	srcs := designSources()
	srcs[2] = designSource(browser, designtest.ServerKey, boardServerName, boardServerHost, srcs[2].Sorts, srcs[2].Status)

	return srcs
}

// showServer makes Navidrome, the third source, the active one through the source menu.
//
// Parameters:
//   - r: the TUI, with the local files active.
func showServer(r *rig.Rig) {
	r.Press(keymap.SourceMenu, keymap.Down, keymap.Down, keymap.Enter)
}

// countServer lists Navidrome once and then the local files again, as the source menu makes each
// active. The sidebar then counts Navidrome's albums.
//
// Parameters:
//   - r: the TUI, with the local files active.
func countServer(r *rig.Rig) {
	showServer(r)
	r.Press(keymap.SourceMenu, keymap.Up, keymap.Up, keymap.Enter)
}

// inFlight hands the TUI keys without running the commands they start. The pages those commands
// load then show as loading.
//
// Parameters:
//   - r: the TUI.
//   - keys: the keys' names.
func inFlight(r *rig.Rig, keys ...string) {
	for _, key := range keys {
		r.Update(r.Key(key))
	}
}

// repeat returns a key n times over.
//
// Parameters:
//   - key: the key.
//   - n: how many times.
//
// Returns:
//   - []string: the keys.
func repeat(key string, n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = key
	}

	return keys
}
