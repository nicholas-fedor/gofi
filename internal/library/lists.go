// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Lists presents gofi's own lists as a source's playlists: Favorites and Recently played first,
// while gofi keeps them, and then the user's playlists.
type Lists struct {
	// own keeps the user's playlists. It tells which plays can still play as it tells it of
	// their entries.
	own *playlists.Library
	// lists are the user's playlists, as the source lists them from own.
	lists *ownPlaylists
	// favs are the favorites, or nil to list no Favorites.
	favs *favorites.Library
	// plays are the plays, or nil to list no Recently played.
	plays *history.Log
}

// Refs and names of gofi's built-in lists, which no playlist of the user's takes, since those
// refs are numbers.
const (
	// FavoritesRef is the Ref of Favorites.
	FavoritesRef = "favorites"
	// RecentRef is the Ref of Recently played.
	RecentRef = "recent"
	// FavoritesTitle names Favorites, from the gofi Playlists board and the sidebar.
	FavoritesTitle = "Favorites"
	// RecentTitle names Recently played, from the gofi Playlists board and the sidebar.
	RecentTitle = "Recently played"
)

// gofi's own lists are a source's playlists.
var _ source.PlaylistBrowser = (*Lists)(nil)

// NewLists returns gofi's own lists.
//
// Parameters:
//   - own: the user's playlists.
//   - favs: the favorites, or nil to list no Favorites.
//   - plays: the plays, or nil to list no Recently played.
//
// Returns:
//   - *Lists: the lists.
func NewLists(own *playlists.Library, favs *favorites.Library, plays *history.Log) *Lists {
	return &Lists{own: own, lists: newOwnPlaylists(own), favs: favs, plays: plays}
}

// Favorites returns every favorite, newest first, as the Favorites detail lists them. Each
// favorite says whether it can still play.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []favorites.Favorite: the favorites, or none while gofi keeps no favorites.
//   - error: the failure to list them.
func (l *Lists) Favorites(ctx context.Context) ([]favorites.Favorite, error) {
	if l.favs == nil {
		return nil, nil
	}

	page, err := l.favs.List(ctx, favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}

	return page.Items, nil
}

// PlaylistTracks returns the tracks that play one of gofi's own lists:
//   - Favorites: the favorite tracks that can still play, newest first.
//   - Recently played: the tracks of the plays that can still play, newest first.
//   - one of the user's playlists: its entries that can still play.
//
// Parameters:
//   - ctx: bounds the queries.
//   - playlist: the Ref of the list.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the failure to list them.
func (l *Lists) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	switch playlist {
	case FavoritesRef:
		favs, err := l.Favorites(ctx)
		if err != nil {
			return nil, err
		}

		return playableFavorites(favs), nil
	case RecentRef:
		plays, err := l.Recent(ctx)
		if err != nil {
			return nil, err
		}

		return playTracks(plays.Plays, plays.Found), nil
	default:
		tracks, err := l.lists.PlaylistTracks(ctx, playlist)
		if err != nil {
			return nil, fmt.Errorf("list playlist: %w", err)
		}

		return tracks, nil
	}
}

// Playlists returns one page of gofi's own lists.
//
// Favorites comes first and counts the favorite tracks and their length. Recently played comes next
// and counts the plays. The user's playlists come after them, in the order the query names, either
// way.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page to return and the order of the user's playlists, one of [playlists.Sorts].
//     A limit of 0 or less returns every list from the offset.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the lists, with how many there are as the total.
//   - error: [catalog.ErrUnsupportedSort] for an order gofi does not offer, or the failure to
//     count or list them.
func (l *Lists) Playlists(ctx context.Context, query catalog.PlaylistQuery) (catalog.Page[catalog.Playlist], error) {
	built, err := l.builtIns(ctx)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	mine, err := l.lists.Playlists(ctx, catalog.PlaylistQuery{
		Offset: 0, Limit: 0, Sort: query.Sort, Reversed: query.Reversed,
	})
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, fmt.Errorf("list playlists: %w", err)
	}

	all := slices.Concat(built, mine.Items)
	start := min(max(query.Offset, 0), len(all))
	end := len(all)

	if query.Limit > 0 {
		end = min(start+query.Limit, end)
	}

	return catalog.Page[catalog.Playlist]{Items: all[start:end], Total: len(all)}, nil
}

// builtIns returns the rows of Favorites and Recently played, for the lists gofi keeps.
//
// Parameters:
//   - ctx: bounds the counts.
//
// Returns:
//   - []catalog.Playlist: the rows.
//   - error: the failure to count them.
func (l *Lists) builtIns(ctx context.Context) ([]catalog.Playlist, error) {
	var rows []catalog.Playlist

	if l.favs != nil {
		page, err := l.favs.List(ctx, favorites.KindTrack, catalog.ListQuery{Offset: 0, Limit: 0})
		if err != nil {
			return nil, fmt.Errorf("list favorites: %w", err)
		}

		var length time.Duration

		for i := range page.Items {
			length += page.Items[i].Duration
		}

		rows = append(rows, builtInList(FavoritesRef, FavoritesTitle, page.Total, length))
	}

	if l.plays != nil {
		page, err := l.plays.List(ctx, catalog.ListQuery{Offset: 0, Limit: 1})
		if err != nil {
			return nil, fmt.Errorf("list plays: %w", err)
		}

		length, err := l.plays.Length(ctx)
		if err != nil {
			return nil, fmt.Errorf("add up plays: %w", err)
		}

		rows = append(rows, builtInList(RecentRef, RecentTitle, page.Total, length))
	}

	return rows, nil
}

// BuiltIn reports whether a Ref is that of one of gofi's built-in lists.
//
// Parameters:
//   - ref: the Ref.
//
// Returns:
//   - bool: whether it is the Ref of Favorites or of Recently played.
func BuiltIn(ref string) bool {
	return ref == FavoritesRef || ref == RecentRef
}

// builtInList returns the row of one of gofi's built-in lists.
//
// Parameters:
//   - ref: the list's Ref.
//   - title: the list's name.
//   - count: how many tracks or plays it holds.
//   - length: the length of its tracks, or 0 for none shown.
//
// Returns:
//   - catalog.Playlist: the row, owned by gofi.
func builtInList(ref, title string, count int, length time.Duration) catalog.Playlist {
	return catalog.Playlist{
		Source: source.PlaylistsKey, Ref: ref, Title: title, Owner: Owner, Count: count, Duration: length,
		Smart: false, ReadOnly: false,
	}
}

// playableFavorites returns the tracks of the favorite tracks that can still play, in order.
//
// Parameters:
//   - favs: the favorites, of every kind.
//
// Returns:
//   - []catalog.Track: the tracks.
func playableFavorites(favs []favorites.Favorite) []catalog.Track {
	tracks := make([]catalog.Track, 0, len(favs))

	for i := range favs {
		if favs[i].Kind == favorites.KindTrack && favs[i].Availability == availability.Available {
			tracks = append(tracks, favs[i].AsTrack())
		}
	}

	return tracks
}
