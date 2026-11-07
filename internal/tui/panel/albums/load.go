// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// pageMsg delivers one page of a source's albums, or why it could not be loaded.
type pageMsg struct {
	list.PageMsg[catalog.Album]
}

// favoriteAlbums lists the favorite albums of one source, newest first, as the source lists its
// own albums. Each has its track count and length as the source gives its tracks.
type favoriteAlbums struct {
	// lister lists the favorites.
	lister panel.FavoriteLister
	// browser lists the source's albums, whose tracks count each favorite album's.
	browser source.Browser
	// key is the key of the source.
	key string
}

// lookupLimit is how many favorite albums' tracks a page looks up at once, and the size of the
// channel that bounds them. A page of a slow server's albums does not wait on each in turn. The
// server is not sent the whole page at once either.
const lookupLimit = 4

// The favorite albums list as a source lists its own.
var _ source.Browser = favoriteAlbums{lister: nil, browser: nil, key: ""}

// Load asks the active source for the pages of albums missing around the cursor. It asks under
// the current generation, so a source switch cancels them. While the artist filter is set, the
// pages hold only that artist's albums. While the grid shows, the pages cover its cards rather
// than the list's rows. The pages come in the order the sort menu puts in use. An open album
// detail asks for its tracks again in a new generation, such as after a refresh.
//
// Returns:
//   - tea.Cmd: one command per missing page and the album detail's tracks, or nil when there is
//     no source or nothing is missing.
func (s *State) Load() tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if !ok {
		return nil
	}

	ctx, gen := s.rt.Lineup.Generation()

	s.albums.Follow(src.Key, gen, s.pager(&src))

	if s.grid.On() {
		return tea.Batch(s.albums.LoadAround(ctx, gen, s.grid.Visible()), s.detail.Load())
	}

	return tea.Batch(s.albums.Load(ctx, gen), s.detail.Load())
}

// Update handles the messages of the Albums view: the pages of albums and the album detail's
// tracks, which arrive whether the view shows or not. It also takes what the TUI hands the views: a
// new listing of the active source, a tab's key, and an artist or an album to open.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
//   - bool: whether the message was the Albums view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pageMsg:
		return s.land(&msg), true
	default:
		if s.detail.Update(msg) {
			return nil, true
		}

		return s.follow(msg)
	}
}

// AlbumTracks returns the tracks of one of the source's albums, as the source lists them.
//
// Parameters:
//   - ctx: bounds the requests.
//   - album: the Ref of the album.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the source's failure.
func (b favoriteAlbums) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	tracks, err := b.browser.AlbumTracks(ctx, album)
	if err != nil {
		return nil, fmt.Errorf("list album: %w", err)
	}

	return tracks, nil
}

// Albums returns one page of the source's favorite albums, newest first. Each has the count and
// the length of its tracks once they load. The page's albums are looked up at once, at most 4 at
// a time. An album whose tracks do not load keeps what its favorite knows of it. The query's
// artist and order do not apply.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, with how many favorite albums the source has as the
//     total.
//   - error: the failure to list the favorites.
func (b favoriteAlbums) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	favs, err := b.lister.From(ctx, favorites.KindAlbum, b.key,
		catalog.ListQuery{Offset: query.Offset, Limit: query.Limit})
	if err != nil {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("list favorite albums: %w", err)
	}

	rows := make([]catalog.Album, 0, len(favs.Items))

	for i := range favs.Items {
		rows = append(rows, favs.Items[i].AsAlbum())
	}

	// Each lookup holds a slot while it runs, so at most 4 run at once.
	slots := make(chan struct{}, lookupLimit)

	var lookups sync.WaitGroup

	for i := range rows {
		lookups.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()

			b.tally(ctx, &rows[i])
		})
	}

	lookups.Wait()

	return catalog.Page[catalog.Album]{Items: rows, Total: favs.Total}, nil
}

// follow takes what the TUI hands the views, which the Albums view follows whether it shows or not:
//   - a new listing of the active source: another source drops the artist filter and the album
//     detail, a refresh lists from the top, a scan keeps the cursor on its album, and a dropped
//     filter lists every album again.
//   - a tab's key, which closes the album detail.
//   - an artist to open, once its source is the active one: the view lists the artist's albums.
//   - an album to open, once its source is the active one: the view lists every album of the
//     source with the album's detail open over them.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the first pages and the detail's tracks, or nil.
//   - bool: whether the message was one the view follows.
func (s *State) follow(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case panel.ListingMsg:
		s.startOver(msg.Why)

		return s.Load(), true
	case panel.TabKeyMsg:
		s.detail.Close()

		return nil, true
	case panel.OpenArtistMsg:
		s.detail.Close()
		s.Filter(Artist{Ref: msg.Artist.Ref, Name: msg.Artist.Name})
		s.Show()

		return s.Load(), true
	case panel.OpenAlbumMsg:
		s.Filter(Artist{Ref: "", Name: ""})
		s.Show()

		return tea.Batch(s.detail.Open(&msg.Album), s.Load()), true
	default:
		return nil, false
	}
}

// land takes in a page of albums and asks for the pages still missing. A page asked for in an
// older generation or of another source is stale and dropped. The outcome of a page that counts
// sets the source's status. Once the total of the full listing is known, it sets the source's
// count too. After a scan listed the local files again, the cursor goes back to its album once
// the album's row lands. The total of one artist's albums does not count the source. Nor does
// the total of a random listing, which counts one sample, or the total of the favorites alone.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *State) land(msg *pageMsg) tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if _, gen := s.rt.Lineup.Generation(); !ok || msg.Key != src.Key || !s.albums.Land(&msg.PageMsg, gen) {
		return nil
	}

	s.rt.Lineup.Report(msg.Gen, msg.Key, msg.Err)

	if msg.Err != nil {
		s.held = ""

		return nil
	}

	total, more := s.albums.Length()
	counts := s.artist.Ref == "" && s.order.inUse(s.artist) != catalog.SortRandom && !s.listsFavorites()

	if !more && counts {
		s.rt.Lineup.Tallied(msg.Key, total)
	}

	s.keep()

	cmd := s.Load()

	// Once every page around the cursor has landed without the album, it is not near enough to
	// find. The cursor stays where it is.
	if s.albums.Idle() {
		s.held = ""
	}

	return cmd
}

// pager returns what asks a source for a page of albums, in the order in use for the listing.
// While the artist filter is set, the pages are filtered to the artist. While Favorites only
// lists them, the pages hold the source's favorite albums alone.
//
// Parameters:
//   - src: the active source.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager, which reads nothing of the state when it asks.
func (s *State) pager(src *source.Connection) list.Pager[catalog.Album] {
	browser, artist, order := src.Browser, s.artist.Ref, s.order.inUse(s.artist)

	if s.listsFavorites() {
		browser = favoriteAlbums{lister: s.rt.Favorites, browser: browser, key: src.Key}
	}

	return func(ctx context.Context, offset, limit int) (catalog.Page[catalog.Album], error) {
		page, err := browser.Albums(ctx, catalog.AlbumQuery{Artist: artist, Offset: offset, Limit: limit, Sort: order})
		if err != nil {
			return catalog.Page[catalog.Album]{}, fmt.Errorf("load albums: %w", err)
		}

		return page, nil
	}
}

// startOver readies the listing to start over, as the reason it does asks.
//
// Parameters:
//   - why: why the listing starts over.
func (s *State) startOver(why panel.Relist) {
	switch why {
	case panel.Switched:
		s.Filter(Artist{Ref: "", Name: ""})
		s.detail.Close()
		s.Show()
	case panel.Rescanned:
		s.rescan()
	case panel.Unfiltered:
		s.Filter(Artist{Ref: "", Name: ""})
		s.Show()
	default:
		// A refresh lists the source from the top.
		s.Show()
	}
}

// tally gives an album the count and the length of its tracks, as the source lists them. It
// keeps the longer of its own length and theirs. An album whose tracks do not load or that has
// none keeps what it has.
//
// Parameters:
//   - ctx: bounds the request.
//   - album: the album.
func (b favoriteAlbums) tally(ctx context.Context, album *catalog.Album) {
	tracks, err := b.browser.AlbumTracks(ctx, album.Ref)
	if err != nil || len(tracks) == 0 {
		return
	}

	var length time.Duration

	for i := range tracks {
		length += tracks[i].Duration
	}

	album.Tracks, album.Duration = len(tracks), max(album.Duration, length)
}
