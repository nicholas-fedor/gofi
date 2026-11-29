// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists_test

import (
	"context"
	"errors"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// fakeLister is a source that lists no albums and serves playlists from memory, as YouTube's does.
//
// Both of its fakes record what they are asked.
type fakeLister struct {
	// albums is the source's browser, which lists no albums.
	albums *library.AlbumsBrowser
	// lists serves the source's playlists.
	lists *playliststest.PlaylistLister
}

// refChecker tells whether a playlist entry can still play by its ref.
//
// An entry whose ref starts with gone has lost its source. One whose ref starts with missing has
// lost its file. Every other entry can play.
type refChecker struct{}

// Sizes of the window the tests draw in, the 120x36 board's.
const (
	// boardWidth is the window's width.
	boardWidth = 120
	// boardHeight is the window's height.
	boardHeight = 36
)

// localName is the name the local files show by.
const localName = "Local"

// Places of the full layout the tests read.
const (
	// fullTop is the full layout's first row below the header.
	fullTop = 1
	// sidebarWidth is how many columns the sidebar takes at the left of the full layout.
	sidebarWidth = 24
)

// refChecker tells the tests' entries apart.
var _ playlists.Checker = refChecker{}

// errPlaylists fails the fake's playlist calls.
var errPlaylists = errors.New("fake: playlists unavailable")

// Check returns each item's availability by its ref.
//
// Parameters:
//   - _: unused.
//   - items: the entries' items.
//
// Returns:
//   - []availability.Availability: the availability of each item, in order.
//   - error: nil.
func (refChecker) Check(_ context.Context, items []queue.Item) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(items))

	for i := range items {
		switch {
		case strings.HasPrefix(items[i].Ref, "gone"):
			found = append(found, availability.SourceGone)
		case strings.HasPrefix(items[i].Ref, "missing"):
			found = append(found, availability.Missing)
		default:
			found = append(found, availability.Available)
		}
	}

	return found, nil
}

// newFakeLister returns a source that lists no albums and the first three of the YouTube board's
// playlists, each holding Liked Music's first twenty videos.
//
// Returns:
//   - *fakeLister: the source's fakes.
func newFakeLister() *fakeLister {
	return &fakeLister{
		albums: rig.ListingBrowser(accountstest.YouTubeKey, 0, 0),
		lists: &playliststest.PlaylistLister{
			Listing: playliststest.YouTubePlaylistRows()[:3], Tracks: playliststest.LikedTracks()[:20],
		},
	}
}

// playlistsRig builds a 120x36 rig over the board's local albums and a YouTube source that lists
// playlists alone.
//
// The local files are active, with their first page landed. Both search through a searcher that
// finds nothing. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - lister: the YouTube source's fakes.
//
// Returns:
//   - *rig.Rig: the rig.
func playlistsRig(t *testing.T, lister *fakeLister) *rig.Rig {
	t.Helper()

	return playlistsRigWith(t, boardFiles(), nil, youtubeSource(lister))
}

// playlistsRigWith builds a 120x36 rig over the local files, more sources and gofi's own
// playlists, with the kinds of source the drivers declare.
//
// The local files are active, with their first page landed. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - files: the local files' browser.
//   - own: gofi's own playlists, or nil for none.
//   - more: the sources after the local files, in display order.
//
// Returns:
//   - *rig.Rig: the rig.
func playlistsRigWith(
	t *testing.T, files *library.AlbumsBrowser, own *playlists.Library, more ...source.Connection,
) *rig.Rig {
	t.Helper()

	local := rig.Over(files)[0]
	local.Searcher = nothingFound()
	local.Name, local.Status = localName, source.StatusConnected

	r := rig.New(t, &rig.Config{
		Settings: nil,
		Options:  func(opts *assembly.Options) { opts.Playlists = own },
		Sources:  append([]source.Connection{local}, more...),
		SignIn:   &accountstest.Accounts{},
	})
	r.Size(boardWidth, boardHeight)

	return r
}

// boardFiles returns a browser of the local files that lists the board's albums.
//
// It records the albums whose tracks it is asked for.
//
// Returns:
//   - *library.AlbumsBrowser: the browser.
func boardFiles() *library.AlbumsBrowser {
	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	return files
}

// nothingFound returns a searcher that finds nothing.
//
// Returns:
//   - *library.Searcher: the searcher.
func nothingFound() *library.Searcher {
	return &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
}

// youtubeSource returns the YouTube source of the playlists tests, which lists playlists alone
// through lister.
//
// Parameters:
//   - lister: the source's fakes.
//
// Returns:
//   - source.Connection: the source.
func youtubeSource(lister *fakeLister) source.Connection {
	return source.Connection{
		Player: source.Player{}, Browser: lister.albums, Artists: nil, Tracks: nil, Lists: lister.lists,
		Searcher: nothingFound(), Link: nil, Art: nil, Avail: nil, Refresh: nil, Test: nil, Err: nil,
		Key: accountstest.YouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube", Host: "",
		Sorts: []catalog.AlbumSort{catalog.SortAdded}, Status: source.StatusUnchecked, InSearch: true,
		PlaylistsOnly: true,
	}
}

// serverSource returns a server of the playlists tests, which lists playlists through lister.
//
// Parameters:
//   - key: the server's key.
//   - name: the server's name.
//   - lister: the server's fakes.
//
// Returns:
//   - source.Connection: the source.
func serverSource(key, name string, lister *fakeLister) source.Connection {
	return source.Connection{
		Player: source.Player{}, Browser: lister.albums, Artists: nil, Tracks: nil, Lists: lister.lists,
		Searcher: nothingFound(), Link: nil, Art: nil, Avail: nil, Refresh: nil, Test: nil, Err: nil,
		Key: key, Name: name, Kind: "subsonic", Label: "Subsonic", Host: "", Sorts: nil,
		Status: source.StatusConnected, InSearch: true, PlaylistsOnly: false,
	}
}

// ownLibrary returns gofi's own playlists in a database of the test's own, which tell the entries
// apart as refChecker does.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *playlists.Library: the playlists.
func ownLibrary(t *testing.T) *playlists.Library {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	lib := playlists.NewLibrary(db, queuetest.Empty)
	lib.UseChecker(refChecker{})

	return lib
}

// ownEntries returns the entries of the gofi playlist of the tests: a local track, one whose
// server is gone, one whose file is missing, and another local track.
//
// Returns:
//   - []queue.Item: the entries' items.
func ownEntries() []queue.Item {
	// entry builds an entry's item.
	entry := func(key, ref, title string) queue.Item {
		return queue.Item{Source: key, Ref: ref, Title: title, Artist: "Massive Attack", Album: "Mezzanine"}
	}

	return []queue.Item{
		entry(source.LocalKey, "/music/angel.flac", "Angel"),
		entry("subsonic:9", "gone-1", "Risingson"),
		entry(source.LocalKey, "missing-1", "Teardrop"),
		entry(source.LocalKey, "/music/dissolved.flac", "Dissolved Girl"),
	}
}

// playlistItems returns the queue items that play a playlist's tracks, each naming the playlist as
// where it was queued from.
//
// Parameters:
//   - tracks: the playlist's tracks.
//   - from: the playlist.
//
// Returns:
//   - []queue.Item: one item per track.
func playlistItems(tracks []catalog.Track, from catalog.Origin) []queue.Item {
	items := make([]queue.Item, 0, len(tracks))

	for i := range tracks {
		item := queue.ItemOf(tracks[i])

		item.From = from

		items = append(items, item)
	}

	return items
}

// entryTitles returns the titles of the entries of the tests' gofi playlist, in order.
//
// Returns:
//   - []string: the titles.
func entryTitles() []string {
	entries := ownEntries()
	titles := make([]string, 0, len(entries))

	for i := range entries {
		titles = append(titles, entries[i].Title)
	}

	return titles
}

// playlistTitles returns the titles of the playlists a fake lists, in order.
//
// Parameters:
//   - lister: the fake.
//
// Returns:
//   - []string: the titles.
func playlistTitles(lister *fakeLister) []string {
	titles := make([]string, 0, len(lister.lists.Listing))

	for i := range lister.lists.Listing {
		titles = append(titles, lister.lists.Listing[i].Title)
	}

	return titles
}

// detailed reports whether the Playlists view shows a playlist's detail.
//
// The detail's breadcrumb names the playlist after the view.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether the breadcrumb names a playlist.
func detailed(r *rig.Rig) bool {
	return strings.Contains(r.Lines()[0], "gofi › Playlists › ")
}

// markedSources returns the sidebar's rows of sources that show as the open view's source.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - []string: the rows.
func markedSources(r *rig.Rig) []string {
	var marked []string

	for _, row := range r.Lines() {
		if strings.HasPrefix(row, "│▎ "+style.GlyphStatus) || strings.HasPrefix(row, "│▎ "+style.GlyphFailed) {
			marked = append(marked, row)
		}
	}

	return marked
}

// menuNames returns the names of the sources the open source menu lists, top down.
//
// The menu is the first box that opens inside the main panel.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - []string: the names.
func menuNames(t *testing.T, r *rig.Rig) []string {
	t.Helper()

	rows := r.Lines()
	left, top := -1, -1

	for at := fullTop + 1; at < len(rows) && top < 0; at++ {
		cells := []rune(rows[at])
		// The box opens right of the main panel's left border, where the sidebar ends.
		if found := slices.Index(cells[sidebarWidth+1:], '╭'); found >= 0 {
			left, top = sidebarWidth+1+found, at
		}
	}

	require.GreaterOrEqual(t, top, 0, "a source menu shows")

	var names []string

	for _, row := range rows[top+1:] {
		cells := []rune(row)
		if cells[left] != '│' {
			break
		}

		inside := cells[left+1:]
		inside = inside[:slices.Index(inside, '│')]

		fields := strings.Fields(string(inside))
		require.GreaterOrEqual(t, len(fields), 2, "a menu row holds a mark and a name")

		names = append(names, fields[1])
	}

	return names
}

// selected returns the texts the frame shows in the cursor's colors, in the order given.
//
// It reads each text on the first row that shows it, and fails the test for a text that does not
// show. The cursor's colors are gofi dark's, which the rig draws in.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - texts: the texts, such as the titles of a list's rows.
//
// Returns:
//   - []string: the texts under the cursor.
func selected(t *testing.T, r *rig.Rig, texts ...string) []string {
	t.Helper()

	// The cursor's sequence ends with bold for a title, so only its colors are compared.
	cursor := strings.TrimSuffix(designtest.SGR(designtest.Palette(t).Cursor), "m")
	rows := r.Rows()

	var under []string

	for _, text := range texts {
		_, at := r.Cell(text)
		if strings.HasPrefix(designtest.StyleAt(t, rows[at], text), cursor) {
			under = append(under, text)
		}
	}

	return under
}

// drawnIn reports whether a cell of the frame shows in a foreground color, whatever its
// background.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - col: the cell's column.
//   - row: the cell's row.
//   - fg: the color.
//
// Returns:
//   - bool: whether the cell's foreground is fg.
func drawnIn(t *testing.T, r *rig.Rig, col, row int, fg color.Color) bool {
	t.Helper()

	rows := r.Rows()
	require.Less(t, row, len(rows), "the row is on the frame")

	// The sequence starts with the foreground and ends with the default background.
	plain := canvas.Style{FG: fg, BG: nil, Bold: false, Italic: false, Underline: false}
	foreground := strings.TrimSuffix(designtest.SGR(plain), "49m")

	return strings.HasPrefix(designtest.CellStyle(t, rows[row], col), foreground)
}
