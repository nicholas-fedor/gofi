// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// Library is the part of the favorites the favorite key changes.
type Library interface {
	// Current returns the favorite of a queue item of a kind.
	Current(ctx context.Context, item *queue.Item, kind favorites.Kind) (favorites.Favorite, error)
	// Toggle marks a favorite, or unmarks it when it is one, and reports whether it marked it.
	Toggle(ctx context.Context, fav *favorites.Favorite) (bool, error)
	// Remove unmarks the favorite with a key and reports whether it was one.
	Remove(ctx context.Context, key favorites.Key) (bool, error)
}

// Stations is the part of the stations a station's favorite finds and keeps stations with.
type Stations interface {
	// Find returns the station the user keeps with an ID, as a play names it.
	Find(ctx context.Context, ref string) (stations.Station, error)
	// Keep returns the station the stations hold with an entry's stream address, adding it with
	// the details known of it when they hold none.
	Keep(ctx context.Context, entry *stations.Entry, details stations.Details) (stations.Station, error)
}

// Favorites marks rows as favorites and unmarks them, as the favorite key and a view's unmark
// ask do, and keeps the marks the change makes.
type Favorites struct {
	// lib is the favorites, or nil while gofi keeps none.
	lib Library
	// kept is the stations the user keeps, or nil while the TUI keeps none.
	kept Stations
	// marks is the marks the change sets.
	marks *Marks
	// run turns the change into a command that runs outside the update loop.
	run Run
}

// toggledMsg reports how a change of the favorites went.
type toggledMsg struct {
	// err is why the favorites did not change, or nil.
	err error
	// stream is the address of the queued radio stream the change marked as its station, or "".
	// The stream's mark follows at once.
	stream string
	// fav is the favorite the change marked or unmarked.
	fav favorites.Favorite
	// added reports whether the change marked it, rather than unmarked it.
	added bool
}

// Copy of the favorites' toasts, from the favorites toasts legend.
const (
	// favoredTitle reports a favorite marked.
	favoredTitle = "Added to favorites"
	// unfavoredTitle reports a favorite unmarked.
	unfavoredTitle = "Removed from favorites"
	// favoriteFailedTitle reports a favorite that could not change. No board shows it.
	favoriteFailedTitle = "Could not change favorites"
)

// errNoStations is the failure of a station favorite in a TUI that keeps no stations.
var errNoStations = errors.New("gofi keeps no stations here")

// NewFavorites returns the favorites the favorite key changes.
//
// Parameters:
//   - lib: the favorites, or nil while gofi keeps none.
//   - kept: the stations the user keeps, or nil.
//   - marks: the marks a change sets.
//   - run: turns a change into a command that runs outside the update loop.
//
// Returns:
//   - *Favorites: the favorites.
func NewFavorites(lib Library, kept Stations, marks *Marks, run Run) *Favorites {
	return &Favorites{lib: lib, kept: kept, marks: marks, run: run}
}

// Land takes in how a change went. The row's mark follows at once, and the views that list the
// favorites list them again. A toast names what changed, or says it could not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the asks for the toast and for the views to list the favorites again, or nil.
//   - bool: whether the message was a change's outcome.
func (f *Favorites) Land(msg tea.Msg) (tea.Cmd, bool) {
	toggled, ok := msg.(toggledMsg)
	if !ok {
		return nil, false
	}

	if toggled.err != nil {
		return panel.Ask(panel.ToastMsg{
			Err: toggled.err, Title: favoriteFailedTitle, Body: toast.LogBody, Kind: toast.Error,
		}), true
	}

	f.marks.Set(toggled.fav.Key(), toggled.added)

	if toggled.stream != "" {
		f.marks.Set(favorites.StreamKey(toggled.stream), toggled.added)
	}

	title := unfavoredTitle
	if toggled.added {
		title = favoredTitle
	}

	body := format.Join(toggled.fav.Title, toggled.fav.Artist)

	return tea.Batch(panel.Ask(panel.ToastMsg{Err: nil, Title: title, Body: body, Kind: toast.Info}),
		panel.Ask(panel.ChangedMsg{Kind: changes.KindFavorites})), true
}

// Remove unmarks a favorite at once, as a view's [panel.UnfavorMsg] asks.
//
// Parameters:
//   - fav: the favorite.
//
// Returns:
//   - tea.Cmd: the change, whose outcome Land takes in, or nil while gofi keeps no favorites.
func (f *Favorites) Remove(fav favorites.Favorite) tea.Cmd {
	lib := f.lib
	if lib == nil {
		return nil
	}

	return f.run(func(ctx context.Context) tea.Msg {
		_, err := lib.Remove(ctx, fav.Key())
		if err != nil {
			err = fmt.Errorf("remove favorite: %w", err)
		}

		return toggledMsg{err: err, fav: fav, stream: "", added: false}
	})
}

// Toggle marks a row as a favorite, or unmarks it when it is one. The row can be a track, an
// album, an artist or a station, a station Browse found, a row of Favorites or Recently played, a
// queue entry, or what plays. The favorites say what the row is now, so the change never acts on
// a mark that is out of date.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - tea.Cmd: the change, whose outcome Land takes in, or nil while gofi keeps no favorites.
func (f *Favorites) Toggle(row *panel.Row) tea.Cmd {
	lib, kept := f.lib, f.kept
	if lib == nil {
		return nil
	}

	if row.Found != nil {
		return f.toggleFound(row.Found)
	}

	stream := ""
	if row.Item != nil && stations.IsStation(row.Item) {
		stream = row.Item.Ref
	}

	shown := *row

	return f.run(func(ctx context.Context) tea.Msg {
		fav, err := favoriteOf(ctx, lib, kept, &shown)
		if err != nil {
			return toggledMsg{err: err, fav: fav, stream: stream, added: false}
		}

		msg := toggled(ctx, lib, &fav)

		msg.stream = stream

		return msg
	})
}

// toggleFound marks a station the radio directory lists as a favorite, or unmarks it when it is
// one. A station the stations do not hold, by its stream address, is added to them with what the
// directory lists of it and marked in one step. A station they hold keeps its place in them
// whichever way the change goes. A name another station has already says so, as an add of it
// does.
//
// Parameters:
//   - found: the station.
//
// Returns:
//   - tea.Cmd: the change, whose outcome Land takes in, or, for a name another station has, the
//     ask for a toast that says so.
func (f *Favorites) toggleFound(found *directory.Station) tea.Cmd {
	lib, kept := f.lib, f.kept
	entry, details := stations.Listed(found)

	return f.run(func(ctx context.Context) tea.Msg {
		station, err := stations.Station{}, errNoStations
		if kept != nil {
			station, err = kept.Keep(ctx, &entry, details)
		}

		fav := favorites.FromStation(&station)

		switch {
		case errors.Is(err, stations.ErrExists):
			return panel.ToastMsg{Err: nil, Title: caption.StationKept, Body: entry.Name, Kind: toast.Info}
		case err != nil:
			return toggledMsg{err: err, fav: fav, stream: "", added: false}
		default:
			return toggled(ctx, lib, &fav)
		}
	})
}

// toggled marks a favorite, or unmarks it when it is one, as the favorites say it is now.
//
// Parameters:
//   - ctx: bounds the queries.
//   - lib: the favorites.
//   - fav: the favorite.
//
// Returns:
//   - toggledMsg: how the change went.
func toggled(ctx context.Context, lib Library, fav *favorites.Favorite) toggledMsg {
	added, err := lib.Toggle(ctx, fav)

	return toggledMsg{err: err, fav: *fav, stream: "", added: added}
}

// favoriteOf returns the favorite a row is, or would be once marked.
//
// Parameters:
//   - ctx: bounds the lookups a station or the current item needs.
//   - lib: the favorites.
//   - kept: the stations the user keeps, which find a played station by its ID, or nil.
//   - row: the row.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - error: why the row is no favorite gofi keeps.
func favoriteOf(ctx context.Context, lib Library, kept Stations, row *panel.Row) (favorites.Favorite, error) {
	switch {
	case row.Favorite != nil:
		return *row.Favorite, nil
	case row.Item != nil:
		fav, err := lib.Current(ctx, row.Item, favorites.KindTrack)
		if err != nil {
			return favorites.Favorite{}, fmt.Errorf("find favorite: %w", err)
		}

		return fav, nil
	case row.Play != nil && row.Kind == favorites.KindStation:
		if kept == nil {
			return favorites.Favorite{}, errNoStations
		}

		station, err := kept.Find(ctx, row.Play.Ref)
		if err != nil {
			return favorites.Favorite{}, fmt.Errorf("find station: %w", err)
		}

		return favorites.FromStation(&station), nil
	case row.Play != nil:
		item := library.PlayItem(row.Play)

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
func listedFavorite(row *panel.Row) (favorites.Favorite, error) {
	switch row.Kind {
	case favorites.KindAlbum:
		return favorites.FromAlbum(&row.Album), nil
	case favorites.KindArtist:
		return favorites.FromArtist(&row.Artist), nil
	case favorites.KindStation:
		return favorites.FromStation(row.Station), nil
	case favorites.KindTrack, favorites.AnyKind:
		item := queue.ItemOf(row.Track)

		return favorites.FromItem(&item, favorites.KindTrack) //nolint:wrapcheck // The kinds' errors say what failed.
	default:
		return favorites.Favorite{}, favorites.ErrBadKind
	}
}
