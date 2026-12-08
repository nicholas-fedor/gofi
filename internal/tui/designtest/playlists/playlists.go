// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// PlaylistLister is a source's playlists served from memory, as a server's or YouTube's are. It
// records what it is asked. It lists the rows of gofi's built-in lists from its favorites and plays
// too, as [library.Lists] does. Its calls fail with the context's error once the context ends, as
// a server's would.
type PlaylistLister struct {
	// Err fails every call when set.
	Err error
	// ByRef holds the tracks of each playlist, by its Ref. A playlist it does not hold has Tracks.
	ByRef map[string][]catalog.Track
	// Listing holds the playlists, in the source's order.
	Listing []catalog.Playlist
	// Tracks are the tracks of any playlist ByRef does not hold.
	Tracks []catalog.Track
	// Favs are the favorites that the Favorites method returns.
	Favs []favorites.Favorite
	// Pages records the playlist queries, in order.
	Pages []catalog.PlaylistQuery
	// Asked records the playlist refs PlaylistTracks was asked for, in order.
	Asked []string
	// Plays are the plays Recent lists.
	Plays library.Plays
}

// PlaylistLibrary is gofi's own playlists kept in memory, which records the changes it is asked
// for and makes none of them.
type PlaylistLibrary struct {
	// Err fails every call when set.
	Err error
	// Rows holds the entries of each playlist, by its ID.
	Rows map[int64][]playlists.Entry
	// Added records the items added to each playlist, by its name.
	Added map[string][]queue.Item
	// Listed holds the playlists, as List lists them.
	Listed []playlists.Playlist
	// Orders records the orders List was asked for, in order.
	Orders []catalog.PlaylistSort
	// Removed records the positions removed in order, each with its playlist's name before it.
	Removed []string
	// Moved records the moves in order, as name from to.
	Moved []string
	// Deleted records the IDs of the playlists deleted, in order.
	Deleted []int64
}

// The fakes serve as a source's playlists and as gofi's own.
var _ source.PlaylistBrowser = (*PlaylistLister)(nil)

// Favorites returns the favorites.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//
// Returns:
//   - []favorites.Favorite: the favorites.
//   - error: the context's error, or Err.
func (l *PlaylistLister) Favorites(ctx context.Context) ([]favorites.Favorite, error) {
	err := l.failure(ctx)
	if err != nil {
		return nil, err
	}

	return slices.Clone(l.Favs), nil
}

// PlaylistTracks records the playlist and returns its tracks.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//   - playlist: the playlist's Ref, which is recorded.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the context's error, or Err.
func (l *PlaylistLister) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	l.Asked = append(l.Asked, playlist)

	err := l.failure(ctx)
	if err != nil {
		return nil, err
	}

	if tracks, ok := l.ByRef[playlist]; ok {
		return slices.Clone(tracks), nil
	}

	return slices.Clone(l.Tracks), nil
}

// Playlists records the query and returns its page of the playlists.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//   - query: the page, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the page, with every playlist's count as the total.
//   - error: the context's error, or Err.
func (l *PlaylistLister) Playlists(
	ctx context.Context, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	l.Pages = append(l.Pages, query)

	err := l.failure(ctx)
	if err != nil {
		return catalog.Page[catalog.Playlist]{Items: nil, Total: 0}, err
	}

	first := min(query.Offset, len(l.Listing))
	last := len(l.Listing)

	if query.Limit > 0 {
		last = min(first+query.Limit, last)
	}

	return catalog.Page[catalog.Playlist]{Items: slices.Clone(l.Listing[first:last]), Total: len(l.Listing)}, nil
}

// Recent returns the plays.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//
// Returns:
//   - library.Plays: the plays.
//   - error: the context's error, or Err.
func (l *PlaylistLister) Recent(ctx context.Context) (library.Plays, error) {
	err := l.failure(ctx)
	if err != nil {
		return library.Plays{Plays: nil, Found: nil}, err
	}

	return library.Plays{Plays: slices.Clone(l.Plays.Plays), Found: slices.Clone(l.Plays.Found)}, nil
}

// failure returns why a call fails.
//
// Parameters:
//   - ctx: the call's context.
//
// Returns:
//   - error: the context's error, Err, or nil.
func (l *PlaylistLister) failure(ctx context.Context) error {
	if ctx.Err() != nil {
		return fmt.Errorf("list playlists: %w", ctx.Err())
	}

	return l.Err
}

// Add records the items added to a playlist.
//
// Parameters:
//   - _: unused.
//   - name: the playlist's name.
//   - items: the items.
//
// Returns:
//   - playlists.Added: the playlist, by its name, and how many items were added.
//   - error: Err.
func (l *PlaylistLibrary) Add(_ context.Context, name string, items []queue.Item) (playlists.Added, error) {
	if l.Err != nil {
		return playlists.Added{Playlist: named(""), Added: 0, Skipped: 0}, l.Err
	}

	if l.Added == nil {
		l.Added = map[string][]queue.Item{}
	}

	l.Added[name] = append(l.Added[name], items...)

	return playlists.Added{Playlist: named(name), Added: len(items), Skipped: 0}, nil
}

// Delete records the playlist deleted.
//
// Parameters:
//   - _: unused.
//   - id: the playlist's ID.
//   - count: how many entries the question showed it holding.
//
// Returns:
//   - playlists.Playlist: the playlist, by its ID and count.
//   - error: Err.
func (l *PlaylistLibrary) Delete(_ context.Context, id int64, count int) (playlists.Playlist, error) {
	if l.Err != nil {
		return named(""), l.Err
	}

	l.Deleted = append(l.Deleted, id)

	deleted := named("")

	deleted.ID, deleted.Count = id, count

	return deleted, nil
}

// Entries returns every entry of a playlist.
//
// Parameters:
//   - _: unused.
//   - id: the playlist's ID.
//   - _: unused.
//
// Returns:
//   - catalog.Page[playlists.Entry]: the entries, with their count as the total.
//   - error: Err, or [playlists.ErrNoPlaylist] for an ID it has no entries for.
func (l *PlaylistLibrary) Entries(
	_ context.Context, id int64, _ catalog.ListQuery,
) (catalog.Page[playlists.Entry], error) {
	rows, err := l.rows(id)
	if err != nil {
		return catalog.Page[playlists.Entry]{Items: nil, Total: 0}, err
	}

	return catalog.Page[playlists.Entry]{Items: rows, Total: len(rows)}, nil
}

// Items returns the items of the entries of a playlist that can still play.
//
// Parameters:
//   - _: unused.
//   - id: the playlist's ID.
//
// Returns:
//   - []queue.Item: the items.
//   - int: how many entries were left out.
//   - error: Err, or [playlists.ErrNoPlaylist] for an ID it has no entries for.
func (l *PlaylistLibrary) Items(_ context.Context, id int64) ([]queue.Item, int, error) {
	rows, err := l.rows(id)
	if err != nil {
		return nil, 0, err
	}

	items := make([]queue.Item, 0, len(rows))

	for i := range rows {
		if rows[i].Availability == availability.Available {
			items = append(items, rows[i].Item)
		}
	}

	return items, len(rows) - len(items), nil
}

// List records the order and returns the playlists as Listed holds them.
//
// Parameters:
//   - _: unused.
//   - order: the order, which is recorded.
//
// Returns:
//   - []playlists.Playlist: the playlists.
//   - error: Err.
func (l *PlaylistLibrary) List(_ context.Context, order catalog.PlaylistSort) ([]playlists.Playlist, error) {
	l.Orders = append(l.Orders, order)

	if l.Err != nil {
		return nil, l.Err
	}

	return slices.Clone(l.Listed), nil
}

// Move records a move.
//
// Parameters:
//   - _: unused.
//   - name: the playlist's name.
//   - from: the entry's position.
//   - to: where it moves.
//
// Returns:
//   - playlists.Playlist: the playlist, by its name.
//   - error: Err.
func (l *PlaylistLibrary) Move(_ context.Context, name string, from, to int) (playlists.Playlist, error) {
	if l.Err != nil {
		return named(""), l.Err
	}

	l.Moved = append(l.Moved, fmt.Sprintf("%s %d %d", name, from, to))

	return named(name), nil
}

// Remove records the positions removed.
//
// Parameters:
//   - _: unused.
//   - name: the playlist's name.
//   - positions: the positions.
//
// Returns:
//   - playlists.Playlist: the playlist, by its name.
//   - error: Err.
func (l *PlaylistLibrary) Remove(_ context.Context, name string, positions []int) (playlists.Playlist, error) {
	if l.Err != nil {
		return named(""), l.Err
	}

	l.Removed = append(l.Removed, fmt.Sprintf("%s %v", name, positions))

	return named(name), nil
}

// rows returns the entries of a playlist.
//
// Parameters:
//   - id: the playlist's ID.
//
// Returns:
//   - []playlists.Entry: the entries.
//   - error: Err, or [playlists.ErrNoPlaylist] for an ID it has no entries for.
func (l *PlaylistLibrary) rows(id int64) ([]playlists.Entry, error) {
	if l.Err != nil {
		return nil, l.Err
	}

	rows, ok := l.Rows[id]
	if !ok {
		return nil, fmt.Errorf("playlist %d: %w", id, playlists.ErrNoPlaylist)
	}

	return slices.Clone(rows), nil
}

// named returns a playlist known by its name alone.
//
// Parameters:
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the playlist.
func named(name string) playlists.Playlist {
	return playlists.Playlist{Created: time.Time{}, Updated: time.Time{}, Name: name, ID: 0, Count: 0, Duration: 0}
}
