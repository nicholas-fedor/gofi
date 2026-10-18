// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// FavoriteKeeper keeps the instance's favorites. Nothing it takes or returns holds an address or
// a credential, apart from the queue Resolve reads the current item of.
type FavoriteKeeper interface {
	// Add marks a favorite, and reports whether it was not one before.
	Add(ctx context.Context, fav *favorites.Favorite) (bool, error)
	// Remove unmarks a favorite, and reports whether it was one.
	Remove(ctx context.Context, key favorites.Key) (bool, error)
	// Resolve returns the favorite a target names, of the queue's current item or a station.
	Resolve(ctx context.Context, queue *playback.Saved, target favorites.Target) (favorites.Favorite, error)
}

// HistoryKeeper keeps the instance's history of plays.
type HistoryKeeper interface {
	// Clear deletes every play, and returns how many there were.
	Clear(ctx context.Context) (int, error)
}

// favoriteParams names what a favorite call marks or unmarks.
type favoriteParams struct {
	// Kind is track, album or artist, for the current item, or station.
	Kind string `json:"kind"`
	// Station is the name of a station, or "" for the current item.
	Station string `json:"station"`
}

// favoriteResult describes the favorite a call marked or unmarked.
type favoriteResult struct {
	// Kind is track, album, artist or station.
	Kind string `json:"kind"`
	// Title is the track's or album's title, the artist's name or the station's name.
	Title string `json:"title"`
	// Artist is the track's or album's artist, or "".
	Artist string `json:"artist"`
	// Changed reports whether the call changed the favorites: it was not one before an add, or
	// was one before a remove.
	Changed bool `json:"changed"`
}

// historyClearedResult is what clearing the history did.
type historyClearedResult struct {
	// Cleared is how many plays were deleted.
	Cleared int `json:"cleared"`
}

// Favorite and history method names.
const (
	// methodFavoriteAdd marks the current item, its album or artist, or a station as a favorite.
	methodFavoriteAdd = "favorite.add"
	// methodFavoriteRemove unmarks a favorite.
	methodFavoriteRemove = "favorite.remove"
	// methodHistoryClear deletes every play.
	methodHistoryClear = "history.clear"
)

// favoriteRefusals are the favorite failures that are the client's mistake.
var favoriteRefusals = []error{
	favorites.ErrBadKind, favorites.ErrNotKept, favorites.ErrAddress, favorites.ErrNoAlbum, favorites.ErrNoArtist,
	stations.ErrNoStation, stations.ErrNotAdded, playlists.ErrNothingPlaying,
}

// The library keeps the instance's favorites, and the log its plays, and so do the keepers that
// tell of each change.
var (
	_ FavoriteKeeper = (*favorites.Library)(nil)
	_ FavoriteKeeper = favorites.Keeper{}
	_ HistoryKeeper  = (*history.Log)(nil)
	_ HistoryKeeper  = history.Keeper{}
)

// favoriteHandlers returns the handlers of the favorite methods.
//
// Parameters:
//   - favs: the instance's favorites, which make the changes.
//
// Returns:
//   - map[string]handler: the handlers by method name.
func (s *Server) favoriteHandlers(favs FavoriteKeeper) map[string]handler {
	remove := func(ctx context.Context, fav *favorites.Favorite) (bool, error) {
		return favs.Remove(ctx, fav.Key())
	}

	return map[string]handler{
		methodFavoriteAdd: withResult(func(ctx context.Context, params favoriteParams) (favoriteResult, error) {
			return s.changeFavorite(ctx, favs, params, favs.Add)
		}),
		methodFavoriteRemove: withResult(func(ctx context.Context, params favoriteParams) (favoriteResult, error) {
			return s.changeFavorite(ctx, favs, params, remove)
		}),
	}
}

// changeFavorite marks or unmarks the favorite a call names: a station by its name, or the
// current item of the instance's queue.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - favs: the instance's favorites.
//   - params: what to mark or unmark.
//   - change: marks or unmarks the favorite, and reports whether that changed the favorites.
//
// Returns:
//   - favoriteResult: the favorite, and whether the call changed the favorites.
//   - error: a refusal for a bad kind, nothing playing, a station not added or a name no station
//     has, or the controller or write failure.
func (s *Server) changeFavorite(
	ctx context.Context, favs FavoriteKeeper, params favoriteParams,
	change func(ctx context.Context, fav *favorites.Favorite) (bool, error),
) (favoriteResult, error) {
	kind, err := favorites.ParseKind(params.Kind)
	if err != nil {
		return favoriteResult{}, favoriteError("find favorite", err)
	}

	var queue playback.Saved

	if params.Station == "" {
		st, stateErr := s.ctrl.State(ctx)
		if stateErr != nil {
			return favoriteResult{}, fmt.Errorf("read state: %w", stateErr)
		}

		queue = st.Saved()
	}

	fav, err := favs.Resolve(ctx, &queue, favorites.Target{Station: params.Station, Kind: kind})
	if err != nil {
		return favoriteResult{}, favoriteError("find favorite", err)
	}

	changed, err := change(ctx, &fav)
	if err != nil {
		return favoriteResult{}, favoriteError("change favorite", err)
	}

	return favoriteResult{Kind: fav.Kind.String(), Title: fav.Title, Artist: fav.Artist, Changed: changed}, nil
}

// favoriteError turns a favorite failure into its wire form: a bad kind, an item that cannot be
// a favorite, nothing playing, or a station not added or of a name no station has is the
// client's mistake, and anything else failed in the instance.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure.
//
// Returns:
//   - error: a [CodeInvalidParams] error with the failure's own message, or the wrapped failure.
func favoriteError(action string, err error) error {
	for _, refusal := range favoriteRefusals {
		if errors.Is(err, refusal) {
			return &Error{Message: err.Error(), Code: CodeInvalidParams}
		}
	}

	return fmt.Errorf("%s: %w", action, err)
}

// historyHandlers returns the handler of the history method.
//
// Parameters:
//   - plays: the instance's history, which clears the plays.
//
// Returns:
//   - map[string]handler: the handler by method name.
func historyHandlers(plays HistoryKeeper) map[string]handler {
	return map[string]handler{
		methodHistoryClear: func(ctx context.Context, _ json.RawMessage) (any, error) {
			cleared, err := plays.Clear(ctx)
			if err != nil {
				return nil, fmt.Errorf("clear history: %w", err)
			}

			return historyClearedResult{Cleared: cleared}, nil
		},
	}
}
