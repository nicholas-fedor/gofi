// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	ownlists "github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// ownListsContextBoard builds the board of gofi's own lists with a right click on Late Night, the
// playlist under the cursor, which opens its context menu below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func ownListsContextBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := ownListsBuild(keepOwnLists, repeat(keymap.Down, playlists.OwnCursor)...)(t, board, width, height)
	r.RightClick(contextCol, playlistsContextRow)

	return r
}

// ownDetailContextBoard builds the board of Late Night's detail with a right click on Roads, its
// second entry, which moves the cursor there and opens the entry's context menu below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func ownDetailContextBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := ownBoard(keepLateNight, playlists.OwnCursor)(t, board, width, height)
	r.RightClick(contextCol, playlistDetailContextRow)

	return r
}

// ownBoards returns how the rig builds these Playlists boards of gofi's own lists:
//   - the listing, newest first, with the cursor on Late Night.
//   - the same with the help overlay open.
//   - the same with a right click on Late Night, which opens its context menu.
//   - the same with the New playlist dialog open on Trip Hop.
//   - the listing with its sort menu open, at 120x36 and 80x24.
//   - the Favorites detail, with its 148 favorites and the cursor on Mezzanine.
//   - the Recently played detail, with its 1,204 plays and the cursor on Glory Box.
//   - Late Night's detail, with three of its entries favorites, and with the Rename playlist dialog
//     or the dialog that asks before it is deleted open over it.
//   - the same with a right click on Roads, which opens its context menu.
//
// Each board plays Dissolved Girl from YouTube. The sidebar counts Navidrome's 11 playlists and
// YouTube's 14, which the Playlists view listed before it listed gofi's own.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func ownBoards(board string) (boardBuild, bool) {
	switch board {
	case "playlists-120x36-gofi":
		return ownListsBuild(keepOwnLists, repeat(keymap.Down, playlists.OwnCursor)...), true
	case "playlists-120x36-context-menu":
		return ownListsContextBoard, true
	case "help-overlay-120x36-playlists":
		return ownListsBuild(keepOwnLists, append(repeat(keymap.Down, playlists.OwnCursor), keymap.Help)...), true
	case "playlists-120x36-new-playlist":
		return newPlaylistBoard, true
	case "playlists-120x36-sort-menu", "playlists-80x24-sort-menu":
		return ownListsBuild(keepOwnLists, keymap.SortMenu), true
	case "playlist-detail-120x36-favorites":
		return ownBoard(keepFavorites, 0, repeat(keymap.Down, 6)...), true
	case "playlist-detail-120x36-recently-played":
		return ownBoard(keepPlays, 1, repeat(keymap.Down, 5)...), true
	case "playlist-detail-120x36-gofi":
		return ownBoard(keepLateNight, playlists.OwnCursor, repeat(keymap.Down, 6)...), true
	case "playlist-detail-120x36-context-menu":
		return ownDetailContextBoard, true
	case "playlist-detail-120x36-rename":
		return ownBoard(keepLateNight, playlists.OwnCursor, append(repeat(keymap.Down, 6), keymap.Edit)...), true
	case "playlist-detail-120x36-delete":
		return ownBoard(keepLateNight, playlists.OwnCursor, append(repeat(keymap.Down, 6), keymap.DeletePlaylist)...), true
	default:
		return nil, false
	}
}

// lateNightShown is how many of Late Night's entries its detail shows.
const lateNightShown = 15

// ownBoard returns the build of a board of gofi's own lists, as [ownListsBuild] lists them, on
// which enter opens the list on a row. Then the keys are pressed.
//
// Parameters:
//   - keep: fills gofi's own lists, the favorites and the plays.
//   - row: the row of the list the detail shows.
//   - keys: the keys, such as down to move the detail's cursor.
//
// Returns:
//   - boardBuild: the build.
func ownBoard(keep func(t *testing.T, cfg *rig.Config), row int, keys ...string) boardBuild {
	return ownListsBuild(keep, slices.Concat(repeat(keymap.Down, row), []string{keymap.Enter}, keys)...)
}

// ownListsBuild returns the build of a board of gofi's own lists.
//
// keep fills the libraries, and the Playlists view lists Navidrome and YouTube and then gofi's own
// lists. Then the keys are pressed.
//
// Parameters:
//   - keep: fills gofi's own lists, the favorites and the plays.
//   - keys: the keys, such as down to move the cursor.
//
// Returns:
//   - boardBuild: the build.
func ownListsBuild(keep func(t *testing.T, cfg *rig.Config), keys ...string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		cfg := listsConfig(t, playlistsSources())
		keepOwnPlaylists(t, cfg)
		keep(t, cfg)

		r := openBoard(t, board, width, height, cfg)
		countServer(r)
		pickListed(r, width, height, "YouTube", boardServerName, "YouTube")

		// The source menu lists gofi's own lists first, four rows above YouTube.
		r.Press(keymap.SourceMenu)
		r.Press(repeat(keymap.Up, 4)...)
		r.Press(keymap.Enter)
		r.Press(keys...)

		return r
	}
}

// keepOwnPlaylists keeps the user's four playlists of the boards, each with as many tracks and as
// long as the gofi board lists.
//
// They are Bristol Sound, Sunday Morning, Road Trip 2026 and Late Night with its 27 entries, made
// in that order, so the newest first lists them as the board does. Late Night takes the ID the
// boards' playback state names. Glory Box's server is gone.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose playlists library keeps them.
func keepOwnPlaylists(t *testing.T, cfg *rig.Config) {
	t.Helper()

	cfg.Playlists = ownlists.NewLibrary(cfg.Session.Store, queuetest.Empty,
		playlists.EntryChecker{Gone: []string{playlists.GoneServerKey}})
	lib, ctx := cfg.Playlists, t.Context()

	// The board shows Late Night's first 15 entries. The 12 after them last as long as the gofi
	// board says the playlist lasts in all.
	late, shown := make([]queue.Item, 0, playlists.LateNightTracks), time.Duration(0)
	for _, entry := range playlists.LateNightEntries()[:lateNightShown] {
		late, shown = append(late, entry.Item), shown+entry.Item.Duration
	}

	rest := fillerItems("Late Night", playlists.LateNightTracks-lateNightShown, playlists.OwnPlaylistRows()[2].Duration-shown)
	for i, entry := range playlists.LateNightEntries()[lateNightShown:] {
		entry.Item.Duration = rest[i].Duration
		late = append(late, entry.Item)
	}

	older := playlists.OwnPlaylistRows()[3:]
	slices.Reverse(older)

	for _, row := range older {
		keepPlaylist(t, cfg, row.Title, fillerItems(row.Title, row.Count, row.Duration))
	}

	keepPlaylist(t, cfg, "Late Night", late)

	got, err := lib.Find(ctx, "Late Night")
	require.NoError(t, err)
	require.Equal(t, int64(playlists.LateNightID), got.ID)
}

// keepPlaylist makes a playlist of the user's and adds its items.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose playlists library keeps it.
//   - name: the playlist's name.
//   - items: its items, in order.
func keepPlaylist(t *testing.T, cfg *rig.Config, name string, items []queue.Item) {
	t.Helper()

	_, err := cfg.Playlists.Create(t.Context(), name)
	require.NoError(t, err)

	_, err = cfg.Playlists.Add(t.Context(), name, items)
	require.NoError(t, err)
}

// fillerItems returns count local tracks of a playlist that last length in all.
//
// Parameters:
//   - name: the playlist's name, which the refs carry.
//   - count: how many tracks.
//   - length: how long they last in all.
//
// Returns:
//   - []queue.Item: the items.
func fillerItems(name string, count int, length time.Duration) []queue.Item {
	each := (length / time.Duration(count)).Truncate(time.Second)
	items := make([]queue.Item, 0, count)

	for i := range count {
		duration := each
		if i == count-1 {
			duration = length - each*time.Duration(count-1)
		}

		items = append(items, queue.Item{
			Source: source.LocalKey, Ref: "/music/" + name + "/" + strconv.Itoa(i) + ".flac", Title: "Track",
			Artist: "Artist", Duration: duration,
		})
	}

	return items
}

// keepFavorites keeps the Favorites board's 148 favorites, newest first.
//
// Teardrop's source is gone and Svefn-g-englar's file is missing. The stations are kept as
// stations, by IDs of their own.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library keeps them.
func keepFavorites(t *testing.T, cfg *rig.Config) {
	t.Helper()

	favs := playlists.BoardFavorites()
	missing := favs[slices.IndexFunc(favs, func(fav favorites.Favorite) bool { return fav.Title == "Svefn-g-englar" })]
	cfg.Favorites = favorites.NewLibrary(cfg.Session.Store, queuetest.Empty,
		playlists.FavoriteChecker{Gone: []string{playlists.GoneServerKey}, Missing: []string{missing.Ref}})

	// The favorites list the newest first, and those added together the last added first.
	for i, fav := range slices.Backward(favs) {
		if fav.Kind == favorites.KindStation {
			fav.Source, fav.Ref = source.RadioKey, strconv.Itoa(i+1)
		}

		_, err := cfg.Favorites.Toggle(t.Context(), []favorites.Favorite{fav})
		require.NoError(t, err)
	}
}

// keepPlays keeps the Recently played board's 1,204 plays, newest first, with the track that plays
// a favorite, and moves the clock to the evening the plays count from.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose log keeps them.
func keepPlays(t *testing.T, cfg *rig.Config) {
	t.Helper()

	recordPlays(t, cfg)
	keepPlaying(t, cfg)
	time.Sleep(time.Until(playlists.RecentNow()))
}

// keepOwnLists keeps what the boards that list gofi's own lists count: the Favorites board's
// favorites and the Recently played board's plays.
//
// These boards show the video that plays as no favorite, so its favorite is kept under a ref of
// its own. Favorites counts as many tracks, as long.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library and log keep them.
func keepOwnLists(t *testing.T, cfg *rig.Config) {
	t.Helper()

	keepFavorites(t, cfg)

	favs := playlists.BoardFavorites()
	playing := favs[slices.IndexFunc(favs, func(fav favorites.Favorite) bool {
		return fav.Ref == playlists.LikedTracks()[playlists.PlayingVideo].Ref
	})]

	_, err := cfg.Favorites.Remove(t.Context(), playing.Key())
	require.NoError(t, err)

	playing.Ref = "own-lists-" + playing.Ref

	_, err = cfg.Favorites.Toggle(t.Context(), []favorites.Favorite{playing})
	require.NoError(t, err)

	recordPlays(t, cfg)
}

// recordPlays records the Recently played board's 1,204 plays, the oldest first.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose log keeps them.
func recordPlays(t *testing.T, cfg *rig.Config) {
	t.Helper()

	for _, play := range slices.Backward(playlists.BoardPlays().Plays) {
		item := library.PlayItem(&play)
		heard := history.Heard{Started: play.Started, StreamTitle: play.StreamTitle, Item: item, Heard: 0}

		require.NoError(t, cfg.History.Record(t.Context(), &heard))
	}
}

// newPlaylistBoard builds the board of gofi's own lists with the New playlist dialog open over the
// listing, on Trip Hop, as n opens it with the cursor on Late Night.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func newPlaylistBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := ownListsBuild(keepOwnLists, append(repeat(keymap.Down, playlists.OwnCursor), keymap.New)...)(t, board, width,
		height)
	r.Run(r.Type("Trip Hop"))

	return r
}

// keepLateNight keeps the favorites of Late Night's boards.
//
// They are Hyperballad, Unfinished Sympathy and Roygbiv among its entries, and the video that plays.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library keeps them.
func keepLateNight(t *testing.T, cfg *rig.Config) {
	t.Helper()

	for _, entry := range playlists.LateNightEntries() {
		if slices.Contains([]string{"Hyperballad", "Unfinished Sympathy", "Roygbiv"}, entry.Item.Title) {
			keepTrack(t, cfg, &entry.Item)
		}
	}

	keepPlaying(t, cfg)
}

// keepPlaying keeps the track a board plays as a favorite, which the player marks.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library keeps it.
func keepPlaying(t *testing.T, cfg *rig.Config) {
	t.Helper()

	st := playlists.YouTubePlayback()
	item, ok := st.CurrentItem()
	require.True(t, ok)

	keepTrack(t, cfg, &item)
}

// keepTrack keeps an item as a favorite track.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library keeps it.
//   - item: the item.
func keepTrack(t *testing.T, cfg *rig.Config, item *queue.Item) {
	t.Helper()

	fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: item})
	require.NoError(t, err)

	_, err = cfg.Favorites.Toggle(t.Context(), []favorites.Favorite{fav})
	require.NoError(t, err)
}
