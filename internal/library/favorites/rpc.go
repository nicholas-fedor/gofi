// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
)

// Remote marks and unmarks the favorites of the running gofi over its socket. Each call's
// failure is the running gofi's, an [*ipc.Error] that is [ipc.CodeInvalidParams] for the
// caller's mistake, or the connection's.
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
}

// targetParams names what a favorite call marks or unmarks.
type targetParams struct {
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

// The favorite methods.
var (
	// markMethod marks the current item, its album or artist, or a station as a favorite.
	markMethod = ipc.Method[targetParams, favoriteResult]{Name: "favorite.add"}
	// unmarkMethod unmarks a favorite.
	unmarkMethod = ipc.Method[targetParams, favoriteResult]{Name: "favorite.remove"}
)

// The running gofi marks its favorites as the library does.
var _ Service = Remote{Client: nil}

// Serve registers the favorite methods of the running gofi, which mark and unmark the favorites
// of lib, whose current item is the running gofi's.
//
// Parameters:
//   - reg: the server.
//   - lib: the running gofi's favorites, which read its queue for the current item.
func Serve(reg ipc.Registrar, lib *Library) {
	ipc.Register(reg, markMethod, func(ctx context.Context, params targetParams) (favoriteResult, error) {
		return change(ctx, params, lib.Mark)
	})
	ipc.Register(reg, unmarkMethod, func(ctx context.Context, params targetParams) (favoriteResult, error) {
		return change(ctx, params, lib.Unmark)
	})
}

// Mark marks what a target names as one of the running gofi's favorites: its current item, that
// item's album or artist, or a station.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: what to mark.
//
// Returns:
//   - Favorite: the favorite's kind, title and artist.
//   - bool: whether it was not a favorite before.
//   - error: the call failure, a [ipc.CodeInvalidParams] error for nothing playing, an item that
//     cannot be a favorite of the kind, or a station not added or of a name no station has.
func (r Remote) Mark(ctx context.Context, target Target) (Favorite, bool, error) {
	return answered(ipc.Call(ctx, r.Client, markMethod, paramsOf(target)))
}

// Unmark unmarks what a target names as one of the running gofi's favorites.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: what to unmark.
//
// Returns:
//   - Favorite: the favorite's kind, title and artist.
//   - bool: whether it was a favorite.
//   - error: the call failure, or a [ipc.CodeInvalidParams] error as [Remote.Mark] returns.
func (r Remote) Unmark(ctx context.Context, target Target) (Favorite, bool, error) {
	return answered(ipc.Call(ctx, r.Client, unmarkMethod, paramsOf(target)))
}

// change marks or unmarks the favorite a call names.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: what to mark or unmark.
//   - apply: marks or unmarks it, and reports whether that changed the favorites.
//
// Returns:
//   - favoriteResult: the favorite, and whether the call changed the favorites.
//   - error: a refusal as the library returns it, such as a bad kind or nothing playing, or the
//     wrapped failure.
func change(
	ctx context.Context, params targetParams,
	apply func(ctx context.Context, target Target) (Favorite, bool, error),
) (favoriteResult, error) {
	kind, err := ParseKind(params.Kind)
	if err != nil {
		return favoriteResult{}, err
	}

	fav, changed, err := apply(ctx, Target{Station: params.Station, Kind: kind})
	if err != nil {
		if _, refused := errors.AsType[ipc.Refusal](err); refused {
			return favoriteResult{}, err
		}

		return favoriteResult{}, fmt.Errorf("change favorite: %w", err)
	}

	return favoriteResult{Kind: fav.Kind.String(), Title: fav.Title, Artist: fav.Artist, Changed: changed}, nil
}

// paramsOf turns a target into its wire form.
//
// Parameters:
//   - target: the target.
//
// Returns:
//   - targetParams: the wire form.
func paramsOf(target Target) targetParams {
	return targetParams{Kind: target.Kind.String(), Station: target.Station}
}

// answered turns the result of a favorite call into the favorite it names.
//
// Parameters:
//   - result: the call's result.
//   - err: the call's failure.
//
// Returns:
//   - Favorite: the favorite's kind, title and artist.
//   - bool: whether the call changed the favorites.
//   - error: err.
func answered(result favoriteResult, err error) (Favorite, bool, error) {
	if err != nil {
		return Favorite{}, false, err
	}

	kind, err := ParseKind(result.Kind)
	if err != nil {
		kind = AnyKind
	}

	return Favorite{
		Added: time.Time{}, Source: "", Ref: "", Title: result.Title, Artist: result.Artist,
		Album: "", AlbumRef: "", Year: 0, Duration: 0, Kind: kind, Availability: availability.Available,
	}, result.Changed, nil
}
