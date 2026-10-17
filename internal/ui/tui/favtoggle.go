// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// favoriteToggledMsg reports how a press of the favorite key went.
type favoriteToggledMsg struct {
	// err is why the favorites did not change, or nil.
	err error
	// stream is the address of the queued radio stream the press marked as its station, or "",
	// whose mark follows at once.
	stream string
	// fav is the favorite the press marked or unmarked.
	fav favorites.Favorite
	// added reports whether the press marked it, rather than unmarked it.
	added bool
}

// Keys and copy of the favorites, from the keymap board and the favorites toasts legend.
const (
	// favoriteKey marks or unmarks the row under the cursor, or what plays in the Now playing view.
	favoriteKey = "*"
	// toastFavoredTitle reports a favorite marked.
	toastFavoredTitle = "Added to favorites"
	// toastUnfavoredTitle reports a favorite unmarked.
	toastUnfavoredTitle = "Removed from favorites"
	// toastFavoriteFailedTitle reports a favorite that could not change. No board shows it.
	toastFavoriteFailedTitle = "Could not change favorites"
)

// errNoStation is returned for a play of a station the user no longer keeps.
var errNoStation = errors.New("the station is gone")

// toggleFavorite marks the row under the cursor as a favorite, or unmarks it when it is one: a
// track, an album, an artist or a station, a row of Favorites or Recently played, a queue entry,
// or what plays while the Now playing view shows. The favorites say what the row is now, so the press never
// acts on a mark that is out of date.
//
// Returns:
//   - tea.Cmd: the change, which delivers a favoriteToggledMsg, or nil while gofi keeps no
//     favorites or the cursor is on no such row.
func (m *Model) toggleFavorite() tea.Cmd {
	lib := m.opts.Favorites

	row, ok := m.actionRow()
	if lib == nil || !ok {
		return nil
	}

	db, stream := m.opts.Store, ""
	if row.item != nil && row.item.Source == sources.RadioKey {
		stream = row.item.Ref
	}

	return m.run(func(ctx context.Context) tea.Msg {
		fav, err := favoriteOf(ctx, lib, db, &row)
		if err != nil {
			return favoriteToggledMsg{err: err, fav: fav, stream: stream, added: false}
		}

		msg := toggle(ctx, lib, &fav)

		msg.stream = stream

		return msg
	})
}

// toggle marks a favorite, or unmarks it when it is one, as the favorites say it is now.
//
// Parameters:
//   - ctx: bounds the queries.
//   - lib: the favorites.
//   - fav: the favorite.
//
// Returns:
//   - favoriteToggledMsg: how the change went.
func toggle(ctx context.Context, lib *favorites.Library, fav *favorites.Favorite) favoriteToggledMsg {
	key := fav.Key()

	found, err := lib.Is(ctx, []favorites.Key{key})
	if err != nil {
		return favoriteToggledMsg{err: fmt.Errorf("find favorite: %w", err), fav: *fav, stream: "", added: false}
	}

	if found[key] {
		_, err = lib.Remove(ctx, key)
	} else {
		_, err = lib.Add(ctx, fav)
	}

	return favoriteToggledMsg{err: err, fav: *fav, stream: "", added: !found[key]}
}

// landFavorite takes in a press of the favorite key: the row's mark follows at once, the views
// that list the favorites list them again, and a toast names what changed, or says it could not.
//
// Parameters:
//   - msg: how the press went.
//
// Returns:
//   - tea.Cmd: the toast's timer and the commands that list the favorites again.
func (m *Model) landFavorite(msg *favoriteToggledMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not change favorites")

		return m.view.toasts.push(toastError, toastFavoriteFailedTitle, toastLogBody)
	}

	m.view.marks.set(msg.fav.Key(), msg.added)

	if msg.stream != "" {
		m.view.marks.set(streamMark(msg.stream), msg.added)
	}

	title := toastUnfavoredTitle
	if msg.added {
		title = toastFavoredTitle
	}

	return tea.Batch(m.view.toasts.push(toastInfo, title, joinDetails(msg.fav.Title, msg.fav.Artist)),
		m.favoritesChanged())
}

// favoritesChanged follows a change to the favorites: the views mark their rows again, the Radio
// view lists its stations again, favorites first, and the Playlists view, while it lists gofi's
// own lists, lists them again, with an open Favorites detail.
//
// Returns:
//   - tea.Cmd: the commands that list them again.
func (m *Model) favoritesChanged() tea.Cmd {
	m.view.marks.changed()

	return tea.Batch(m.view.radio.reload(), m.playlistsChanged())
}

// favoriteOf returns the favorite a row is, or would be once marked.
//
// Parameters:
//   - ctx: bounds the lookups a station or the current item needs.
//   - lib: the favorites.
//   - db: the database, which finds a played station by its ID, or nil.
//   - row: the row.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - error: why the row is no favorite gofi keeps.
func favoriteOf(
	ctx context.Context, lib *favorites.Library, db *store.Store, row *actionRow,
) (favorites.Favorite, error) {
	switch {
	case row.favorite != nil:
		return *row.favorite, nil
	case row.item != nil:
		fav, err := lib.Current(ctx, row.item, favorites.KindTrack)
		if err != nil {
			return favorites.Favorite{}, fmt.Errorf("find favorite: %w", err)
		}

		return fav, nil
	case row.play != nil && row.kind == favorites.KindStation:
		station, err := stationWithID(ctx, db, row.play.Ref)
		if err != nil {
			return favorites.Favorite{}, err
		}

		return favorites.FromStation(&station), nil
	case row.play != nil:
		item := playItem(row.play)

		return favorites.FromItem(&item, favorites.KindTrack) //nolint:wrapcheck // The kinds' errors say what failed.
	default:
		return listedFavorite(row)
	}
}

// listedFavorite returns the favorite of a row a listing shows: a track, an album, an artist or
// a station of the Radio view.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - error: why the row is no favorite gofi keeps.
func listedFavorite(row *actionRow) (favorites.Favorite, error) {
	switch row.kind {
	case favorites.KindAlbum:
		return favorites.FromAlbum(&row.album), nil
	case favorites.KindArtist:
		return favorites.FromArtist(&row.artist), nil
	case favorites.KindStation:
		station := stations.Station{
			Added: row.station.added, Name: row.station.name, URL: row.station.url, Genre: row.station.genre,
			Codec: row.station.codec, Country: row.station.country, Description: "", Homepage: "", UUID: "",
			ID: row.station.id, Kbps: row.station.kbps, Variable: row.station.variable,
		}

		return favorites.FromStation(&station), nil
	case favorites.KindTrack, favorites.AnyKind:
		item := row.track.Item()

		return favorites.FromItem(&item, favorites.KindTrack) //nolint:wrapcheck // The kinds' errors say what failed.
	default:
		return favorites.Favorite{}, favorites.ErrBadKind
	}
}

// stationWithID returns the station the user added with an ID, as a play names it.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database, or nil.
//   - ref: the station's ID, as a play keeps it.
//
// Returns:
//   - stations.Station: the station.
//   - error: errNoStation for one gofi no longer keeps, or the query failure.
func stationWithID(ctx context.Context, db *store.Store, ref string) (stations.Station, error) {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || db == nil {
		return stations.Station{}, errNoStation
	}

	all, err := stations.List(ctx, db)
	if err != nil {
		return stations.Station{}, fmt.Errorf("list stations: %w", err)
	}

	at := slices.IndexFunc(all, func(station stations.Station) bool { return station.ID == id })
	if at < 0 {
		return stations.Station{}, errNoStation
	}

	return all[at], nil
}
