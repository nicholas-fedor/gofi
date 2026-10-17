// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
)

// ownLists lists gofi's own playlists for the Playlists view: Favorites and Recently played
// first, while gofi keeps them, and then the user's playlists, as [gofi.Source] lists them.
type ownLists struct {
	// own keeps the user's playlists, and tells which plays can still play as it tells it of
	// their entries.
	own *playlists.Library
	// lists are the user's playlists, as the gofi source lists them from own.
	lists *gofi.Source
	// favs are the favorites, or nil to list no Favorites.
	favs *favorites.Library
	// plays are the plays, or nil to list no Recently played.
	plays *history.Log
}

// Refs and names of gofi's built-in lists, which no playlist of the user's takes, since those
// refs are numbers.
const (
	// favoritesRef is the Ref of Favorites.
	favoritesRef = "favorites"
	// recentRef is the Ref of Recently played.
	recentRef = "recent"
	// favoritesTitle names Favorites, from the gofi Playlists board.
	favoritesTitle = "Favorites"
	// recentTitle names Recently played, from the gofi Playlists board.
	recentTitle = "Recently played"
)

// gofi's own lists are a source's playlists.
var _ sources.PlaylistBrowser = ownLists{own: nil, lists: nil, favs: nil, plays: nil}

// PlaylistTracks returns the tracks that play one of gofi's own lists: the favorite tracks that
// can still play, newest first, the tracks of the plays that can still play, newest first, or the
// entries of one of the user's playlists that can.
//
// Parameters:
//   - ctx: bounds the queries.
//   - playlist: the Ref of the list.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: the failure to list them.
func (o ownLists) PlaylistTracks(ctx context.Context, playlist string) ([]sources.Track, error) {
	switch playlist {
	case favoritesRef:
		favs, err := o.favorites(ctx)
		if err != nil {
			return nil, err
		}

		return playableFavorites(favs), nil
	case recentRef:
		plays, err := o.recent(ctx)
		if err != nil {
			return nil, err
		}

		return playTracks(plays.plays, plays.found), nil
	default:
		tracks, err := o.lists.PlaylistTracks(ctx, playlist)
		if err != nil {
			return nil, fmt.Errorf("list playlist: %w", err)
		}

		return tracks, nil
	}
}

// Playlists returns one page of gofi's own lists: Favorites, which counts the favorite tracks and
// their length, Recently played, which counts the plays, and the user's playlists after them.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page to return. A limit of 0 or less returns every list from the offset.
//
// Returns:
//   - sources.Page[sources.Playlist]: the lists, with how many there are as the total.
//   - error: the failure to count or list them.
func (o ownLists) Playlists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Playlist], error) {
	built, err := o.builtIns(ctx)
	if err != nil {
		return sources.Page[sources.Playlist]{}, err
	}

	mine, err := o.lists.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return sources.Page[sources.Playlist]{}, fmt.Errorf("list playlists: %w", err)
	}

	all := slices.Concat(built, mine.Items)
	start := min(max(query.Offset, 0), len(all))
	end := len(all)

	if query.Limit > 0 {
		end = min(start+query.Limit, end)
	}

	return sources.Page[sources.Playlist]{Items: all[start:end], Total: len(all)}, nil
}

// builtIns returns the rows of Favorites and Recently played, for the lists gofi keeps.
//
// Parameters:
//   - ctx: bounds the counts.
//
// Returns:
//   - []sources.Playlist: the rows.
//   - error: the failure to count them.
func (o ownLists) builtIns(ctx context.Context) ([]sources.Playlist, error) {
	var rows []sources.Playlist

	if o.favs != nil {
		page, err := o.favs.List(ctx, favorites.KindTrack, sources.ListQuery{Offset: 0, Limit: 0})
		if err != nil {
			return nil, fmt.Errorf("list favorites: %w", err)
		}

		var length time.Duration

		for i := range page.Items {
			length += page.Items[i].Duration
		}

		rows = append(rows, ownList(favoritesRef, favoritesTitle, page.Total, length))
	}

	if o.plays != nil {
		page, err := o.plays.List(ctx, sources.ListQuery{Offset: 0, Limit: 1})
		if err != nil {
			return nil, fmt.Errorf("list plays: %w", err)
		}

		rows = append(rows, ownList(recentRef, recentTitle, page.Total, 0))
	}

	return rows, nil
}

// favorites returns every favorite, newest first, each with whether it can still play.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []favorites.Favorite: the favorites.
//   - error: the failure to list them.
func (o ownLists) favorites(ctx context.Context) ([]favorites.Favorite, error) {
	if o.favs == nil {
		return nil, nil
	}

	page, err := o.favs.List(ctx, favorites.AnyKind, sources.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}

	return page.Items, nil
}

// recent returns every play, newest first, each with whether it can still play.
//
// Parameters:
//   - ctx: bounds the queries.
//
// Returns:
//   - heardPlays: the plays.
//   - error: the failure to list or check them.
func (o ownLists) recent(ctx context.Context) (heardPlays, error) {
	if o.plays == nil {
		return heardPlays{plays: nil, found: nil}, nil
	}

	page, err := o.plays.List(ctx, sources.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return heardPlays{plays: nil, found: nil}, fmt.Errorf("list plays: %w", err)
	}

	found, err := playsAvailable(ctx, o.own, page.Items)
	if err != nil {
		return heardPlays{plays: nil, found: nil}, err
	}

	return heardPlays{plays: page.Items, found: found}, nil
}

// ownList returns the row of one of gofi's built-in lists.
//
// Parameters:
//   - ref: the list's Ref.
//   - title: the list's name.
//   - count: how many tracks or plays it holds.
//   - length: the length of its tracks, or 0 for none shown.
//
// Returns:
//   - sources.Playlist: the row, owned by gofi.
func ownList(ref, title string, count int, length time.Duration) sources.Playlist {
	return sources.Playlist{
		Source: sources.PlaylistsKey, Ref: ref, Title: title, Owner: gofi.Owner, Count: count, Duration: length,
	}
}

// builtIn reports whether a Ref names one of gofi's built-in lists.
//
// Parameters:
//   - ref: the Ref.
//
// Returns:
//   - bool: whether it is Favorites' or Recently played's.
func builtIn(ref string) bool {
	return ref == favoritesRef || ref == recentRef
}

// playableFavorites returns the tracks of the favorite tracks that can still play, in order.
//
// Parameters:
//   - favs: the favorites, of every kind.
//
// Returns:
//   - []sources.Track: the tracks.
func playableFavorites(favs []favorites.Favorite) []sources.Track {
	tracks := make([]sources.Track, 0, len(favs))

	for i := range favs {
		if favs[i].Kind == favorites.KindTrack && favs[i].Availability == playlists.Available {
			tracks = append(tracks, favoriteTrack(&favs[i]))
		}
	}

	return tracks
}

// favoriteTrack returns the track a favorite shows as, of any kind: its title, its artist, its
// album and its length, under its own source and ref.
//
// Parameters:
//   - fav: the favorite.
//
// Returns:
//   - sources.Track: the track.
func favoriteTrack(fav *favorites.Favorite) sources.Track {
	return sources.Track{
		Source: fav.Source, Ref: fav.Ref, Title: fav.Title, Artist: fav.Artist, Album: fav.Album,
		AlbumRef: fav.AlbumRef, Genre: "", Format: playback.Format{}, Gain: playback.Gain{}, Year: fav.Year, Disc: 0,
		Number: 0, Duration: fav.Duration,
	}
}
