// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// listsRig is a rig over a database of its own that keeps gofi's own playlists, the favorites and
// the plays, with the local files' design albums, at 120x36.
//
// The rig holds timers, which leaves a toast on the frame.
type listsRig struct {
	// r is the rig.
	r *rig.Rig
	// own keeps gofi's own playlists.
	own *playlists.Library
	// favs keeps the favorites.
	favs *favorites.Library
	// files is the local files' browser.
	files *library.AlbumsBrowser
	// searcher is the local files' searcher, which finds nothing until a test sets its reply.
	searcher *library.Searcher
}

// Text the frame shows of the Add to playlist menu.
const (
	// addToTitle is the menu's title.
	addToTitle = "Add to playlist"
	// lateNight is the name of the one playlist of gofi's own the tests keep.
	lateNight = "Late Night"
)

// searchMarkCol is the cell of the Search view's gutter at 120 columns, right against the
// titles, where the board marks the favorites.
const searchMarkCol = 25

// TestSearchFavorite covers the favorite key in the Search view's results.
//
// On the artist, it marks the artist with no mark in the results. On an album and on a track, it
// marks them in their gutter. Pressed again, it unmarks the track.
//
// What is marked shows in the favorites the session keeps.
func TestSearchFavorite(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lr, found := favSearchRig(t)
		r, pal := lr.r, designtest.Palette(t)

		r.Press(keymap.Favorite)
		assert.True(t, lr.favored(t, favorites.ArtistKey(&found.Artists[0])))
		assert.Contains(t, r.Toasts(), rig.Toast{Title: "Added to favorites", Body: "Boards of Canada"})
		assert.Equal(t, " ", searchMark(t, r, "Boards of Canada"), "the results mark no artist")

		r.Press(keymap.Down, keymap.Favorite)
		assert.True(t, lr.favored(t, favorites.AlbumKey(&found.Albums[0])))
		assert.Equal(t, style.GlyphFavorite, searchMark(t, r, found.Albums[0].Title))

		assert.Equal(t, designtest.SGR(pal.Cursor), cellStyle(t, r, found.Albums[0].Title),
			"the cursor row's mark takes the selection text")

		for range len(found.Albums) {
			r.Press(keymap.Down)
		}

		on := focused(t, r)
		require.Equal(t, "TRACKS", on.label)

		track := trackTitled(t, found.Tracks, on.title)

		r.Press(keymap.Favorite)
		assert.True(t, lr.favored(t, favorites.TrackKey(track.Source, track.Ref)))
		assert.Equal(t, style.GlyphFavorite, searchMark(t, r, track.Title))

		r.Press(keymap.Up)
		assert.Equal(t, designtest.SGR(pal.Accent), cellStyle(t, r, track.Title), "a mark away from the cursor is the accent")

		r.Press(keymap.Down, keymap.Favorite)
		assert.False(t, lr.favored(t, favorites.TrackKey(track.Source, track.Ref)))
		assert.Equal(t, " ", searchMark(t, r, track.Title))
	})
}

// TestSearchFavoriteTyping covers the favorite and add to playlist keys while the search input has
// focus, which type into the query.
func TestSearchFavoriteTyping(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lr, _ := favSearchRig(t)
		r := lr.r

		r.Press(keymap.Esc)
		require.True(t, typing(t, r))

		r.Press(keymap.Favorite, keymap.AddTo)

		assert.Contains(t, headerRow(r), "▎/ boards*P▏")
		assert.NotContains(t, r.Frame(), addToTitle)
		assert.Empty(t, r.Toasts())
	})
}

// TestSearchAddTo covers the add to playlist key in the Search view's results.
//
// The artist opens no menu. An album opens the menu with all its tracks. The menu takes the keys
// while it shows, and the results' cursor does not move. A track opens the menu with the track.
//
// What each menu would add shows once enter adds it to the one playlist. The album's menu adds the
// album's tracks, loaded from its source. The track's menu adds the track.
func TestSearchAddTo(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lr, found := favSearchRig(t)
		r := lr.r
		lr.files.Tracks = library.DetailTracks()

		_, err := lr.own.Create(t.Context(), lateNight)
		require.NoError(t, err)

		r.Press(keymap.AddTo)
		assert.NotContains(t, r.Frame(), addToTitle, "an artist opens no menu")

		r.Press(keymap.Down, keymap.AddTo)
		require.Contains(t, r.Frame(), addToTitle, "the menu shows over the results")

		before := focused(t, r)
		chosen := menuStyle(t, r, lateNight)

		r.Press("j")
		assert.Equal(t, chosen, menuStyle(t, r, "+ New playlist"), "the menu takes the keys")
		assert.NotEqual(t, chosen, menuStyle(t, r, lateNight))
		assert.Equal(t, before, focused(t, r))

		r.Press(keymap.Esc)
		require.NotContains(t, r.Frame(), addToTitle)
		assert.False(t, typing(t, r), "esc closes the menu alone")

		r.Press(keymap.AddTo, keymap.Enter)
		assert.Contains(t, r.Toasts(), rig.Toast{
			Title: "Added to " + lateNight,
			Body:  fmt.Sprintf("%s · %d tracks", found.Albums[0].Title, len(library.DetailTracks())),
		})
		assert.Equal(t, []string{found.Albums[0].Ref}, lr.files.Refs, "the album's tracks load")
		assert.Equal(t, titlesOf(library.DetailTracks()), lr.entries(t), "the menu adds all the album's tracks")

		// The board's frame shows five of the six albums, so five rows lead to the first track.
		for range len(found.Albums) - 1 {
			r.Press(keymap.Down)
		}

		r.Press(keymap.AddTo)
		require.Contains(t, r.Frame(), addToTitle)

		r.Press(keymap.Enter)
		entries := lr.entries(t)
		require.Len(t, entries, len(library.DetailTracks())+1)
		assert.Equal(t, found.Tracks[0].Title, entries[len(entries)-1], "the menu adds the track")
	})
}

// TestSearchMarksLoad covers the Search view asking which of its results are favorites as they
// land.
//
// An album and a track marked before the search show their marks in their rows' gutter cells. The
// artist and the other rows show none.
func TestSearchMarksLoad(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lr := newListsRig(t)
		found := library.SearchResults()

		lr.favor(t, favorites.FromAlbum(&found.Albums[2]))

		item := queue.ItemOf(found.Tracks[0])
		fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &item})
		require.NoError(t, err)
		lr.favor(t, fav)
		artist, err := favorites.Resolve(t.Context(), nil, nil,
			&favorites.Subject{Artist: found.Artists[0], Kind: favorites.KindArtist})
		require.NoError(t, err)
		lr.favor(t, artist)

		lr.searcher.Reply = library.AnswerWith(0, found, nil)
		searched(t, lr.r, "boards")

		assert.Equal(t, style.GlyphFavorite, searchMark(t, lr.r, found.Albums[2].Title))
		assert.Equal(t, style.GlyphFavorite, searchMark(t, lr.r, found.Tracks[0].Title))
		assert.Equal(t, " ", searchMark(t, lr.r, found.Albums[0].Title))
		assert.Equal(t, " ", searchMark(t, lr.r, "Boards of Canada"), "the results mark no artist")
	})
}

// newListsRig builds the rig, with nothing kept yet, and sizes it to the 120x36 board.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *listsRig: the rig.
func newListsRig(t *testing.T) *listsRig {
	t.Helper()

	db := ownStore(t)
	own, favs, plays := playlists.NewLibrary(db, queuetest.Empty, availability.New(db, os.Stat)), favorites.NewLibrary(db, queuetest.Empty, favorites.NewStoreChecker(db, os.Stat)), history.NewLog(db)

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	local := localFiles(files)
	searcher, ok := local.Searcher.(*library.Searcher)
	require.True(t, ok)

	r := rig.New(t, &rig.Config{
		Settings: map[string]string{settings.MouseKey: "false"},
		Options: func(opts *assembly.Options) {
			opts.Playlists, opts.Favorites, opts.History = own, favs, plays
		},
		Sources:    []source.Connection{local},
		HoldTimers: true,
	})
	r.Size(120, 36)

	return &listsRig{r: r, own: own, favs: favs, files: files, searcher: searcher}
}

// favSearchRig returns the lists rig with the results of the search for "boards" loaded.
//
// The local files find the Search board's artist, albums and tracks. The results are in focus on
// the artist. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *listsRig: the rig.
//   - catalog.Results: what the local files found.
func favSearchRig(t *testing.T) (*listsRig, catalog.Results) {
	t.Helper()

	lr := newListsRig(t)
	found := library.SearchResults()

	lr.searcher.Reply = library.AnswerWith(0, found, nil)

	searched(t, lr.r, "boards")
	lr.r.Press(keymap.Down)
	require.False(t, typing(t, lr.r))
	require.Equal(t, "ARTISTS", focused(t, lr.r).label)

	return lr, found
}

// favor marks a favorite, as a command does, which tells the TUI.
//
// Parameters:
//   - t: the test.
//   - fav: the favorite.
func (lr *listsRig) favor(t *testing.T, fav favorites.Favorite) {
	t.Helper()

	_, err := lr.favs.Toggle(t.Context(), []favorites.Favorite{fav})
	require.NoError(t, err)

	lr.r.Send(ask.ChangedMsg{Kind: changes.KindFavorites})
}

// favored reports whether the favorites the session keeps hold a key.
//
// Parameters:
//   - t: the test.
//   - key: the key.
//
// Returns:
//   - bool: whether the key is a favorite.
func (lr *listsRig) favored(t *testing.T, key favorites.Key) bool {
	t.Helper()

	marked, err := lr.favs.Is(t.Context(), []favorites.Key{key})
	require.NoError(t, err)

	return marked[key]
}

// entries returns the titles of the entries of the one playlist of gofi's own, in order.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []string: the titles.
func (lr *listsRig) entries(t *testing.T) []string {
	t.Helper()

	kept, err := lr.own.Find(t.Context(), lateNight)
	require.NoError(t, err)

	page, err := lr.own.Entries(t.Context(), kept.ID, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)

	titles := make([]string, 0, len(page.Items))
	for i := range page.Items {
		titles = append(titles, page.Items[i].Item.Title)
	}

	return titles
}

// searchMark returns the gutter cell of the Search view's row that shows a title.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - title: the row's title.
//
// Returns:
//   - string: the cell.
func searchMark(t *testing.T, r *rig.Rig, title string) string {
	t.Helper()

	for _, row := range r.Lines() {
		if cells := []rune(row); len(cells) > searchMarkCol && strings.HasPrefix(string(cells[searchMarkCol+1:]), title) {
			return string(cells[searchMarkCol])
		}
	}

	require.Failf(t, "no row", "the Search view shows no row of %s", title)

	return ""
}

// cellStyle returns the style of the cell left of a title on the frame, the Search view's
// gutter.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - title: the title.
//
// Returns:
//   - string: the cell's escape sequence, or "" when no row shows the title.
func cellStyle(t *testing.T, r *rig.Rig, title string) string {
	t.Helper()

	rows := r.Rows()

	for row, line := range r.Lines() {
		if cells := []rune(line); len(cells) > searchMarkCol && strings.HasPrefix(string(cells[searchMarkCol+1:]), title) {
			return designtest.CellStyle(t, rows[row], searchMarkCol)
		}
	}

	return ""
}

// menuStyle returns the escape sequence a row of the Add to playlist menu starts its name with.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - name: the row's name.
//
// Returns:
//   - string: the escape sequence.
func menuStyle(t *testing.T, r *rig.Rig, name string) string {
	t.Helper()

	_, row := r.Cell("│ " + name)

	return designtest.StyleAt(t, r.Rows()[row], name)
}

// trackTitled returns the track with a title, and fails the test when none has it.
//
// Parameters:
//   - t: the test.
//   - tracks: the tracks.
//   - title: the title.
//
// Returns:
//   - catalog.Track: the track.
func trackTitled(t *testing.T, tracks []catalog.Track, title string) catalog.Track {
	t.Helper()

	for i := range tracks {
		if tracks[i].Title == title {
			return tracks[i]
		}
	}

	require.Failf(t, "no track", "no track is titled %s", title)

	return catalog.Track{}
}

// titlesOf returns the titles of tracks, in order.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []string: the titles.
func titlesOf(tracks []catalog.Track) []string {
	titles := make([]string, 0, len(tracks))
	for i := range tracks {
		titles = append(titles, tracks[i].Title)
	}

	return titles
}
