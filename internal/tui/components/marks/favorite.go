// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"context"
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Library is the part of the favorites the favorite key changes.
type Library interface {
	// Current returns the favorite of a queue item of a kind.
	Current(ctx context.Context, item *queue.Item, kind favorites.Kind) (favorites.Favorite, error)
	// Toggle marks every favorite of a set, or unmarks them all when each is one already, and
	// reports whether it marked them.
	Toggle(ctx context.Context, favs []favorites.Favorite) (bool, error)
	// Remove unmarks the favorite with a key and reports whether it was one.
	Remove(ctx context.Context, key favorites.Key) (bool, error)
}

// Stations is the part of the stations a station's favorite finds and keeps stations with.
type Stations interface {
	// Find returns the station the user keeps with an ID, as a play names it.
	Find(ctx context.Context, ref string) (stations.Station, error)
	// Keep returns the station the user keeps with an entry's stream address. It adds the
	// station, with the details known of it, when the user keeps none.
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
	run ask.Run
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

// toggledAllMsg reports how a change of several rows' favorites went.
type toggledAllMsg struct {
	// err is why the favorites did not change, or nil.
	err error
	// favs are the favorites the change marked or unmarked.
	favs []favorites.Favorite
	// added reports whether the change marked them, rather than unmarked them.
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
func NewFavorites(lib Library, kept Stations, marks *Marks, run ask.Run) *Favorites {
	return &Favorites{lib: lib, kept: kept, marks: marks, run: run}
}

// Land takes in how a change went. The row's mark follows at once, and the views that list the
// favorites list them again. A toast says what changed, or that it could not. A change of several
// rows gets one toast, which counts them.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the asks for the toast and for the views to list the favorites again, or nil.
//   - bool: whether the message was a change's outcome.
func (f *Favorites) Land(msg tea.Msg) (tea.Cmd, bool) {
	if all, ok := msg.(toggledAllMsg); ok {
		return f.landAll(&all), true
	}

	toggled, ok := msg.(toggledMsg)
	if !ok {
		return nil, false
	}

	if toggled.err != nil {
		return ask.Ask(ask.ToastMsg{
			Err: toggled.err, Title: favoriteFailedTitle, Body: ask.FailureBody(toggled.err), Kind: ask.Error,
		}), true
	}

	f.marks.set(toggled.fav.Key(), toggled.added)

	if toggled.stream != "" {
		f.marks.set(favorites.StreamKey(toggled.stream), toggled.added)
	}

	title := unfavoredTitle
	if toggled.added {
		title = favoredTitle
	}

	body := format.Join(toggled.fav.Title, toggled.fav.Artist)

	return tea.Batch(ask.Ask(ask.ToastMsg{Err: nil, Title: title, Body: body, Kind: ask.Info}),
		ask.Ask(ask.ChangedMsg{Kind: changes.KindFavorites})), true
}

// Remove unmarks favorites at once, as a view's ask to unmark them does. Several favorites get one
// toast, which counts them.
//
// Parameters:
//   - favs: the favorites.
//
// Returns:
//   - tea.Cmd: the change, whose outcome Land takes in, or nil while gofi keeps no favorites or
//     none is given.
func (f *Favorites) Remove(favs []favorites.Favorite) tea.Cmd {
	lib := f.lib
	if lib == nil || len(favs) == 0 {
		return nil
	}

	// The change runs outside the update loop, on its own copy of the favorites.
	held := slices.Clone(favs)

	return f.run(func(ctx context.Context) tea.Msg {
		var err error

		for i := range held {
			_, err = lib.Remove(ctx, held[i].Key())
			if err != nil {
				err = fmt.Errorf("remove favorite: %w", err)

				break
			}
		}

		if len(held) == 1 {
			return toggledMsg{err: err, fav: held[0], stream: "", added: false}
		}

		return toggledAllMsg{err: err, favs: held, added: false}
	})
}

// Toggle marks a row as a favorite, or unmarks it when it is one.
//
// The row can be a track, an album, an artist or a station, a station Browse found, a row of
// Favorites or Recently played, a queue entry, or what plays. The change reads what the row is
// now from the favorites. It never acts on a mark that is out of date.
//
// Parameters:
//   - sub: what the row's favorite is made of.
//   - found: the row's station, for a station the radio directory lists, or nil.
//
// Returns:
//   - tea.Cmd: the change, whose outcome Land takes in, or nil while gofi keeps no favorites.
func (f *Favorites) Toggle(sub *favorites.Subject, found *directory.Station) tea.Cmd {
	lib, kept := f.lib, f.kept
	if lib == nil {
		return nil
	}

	if found != nil {
		return f.toggleFound(found)
	}

	stream := ""
	if sub.Item != nil && stations.IsStation(sub.Item) {
		stream = sub.Item.Ref
	}

	// The change runs outside the update loop, on its own copy of the subject.
	held := *sub

	return f.run(func(ctx context.Context) tea.Msg {
		fav, err := favorites.Resolve(ctx, lib, kept, &held)
		if err != nil {
			return toggledMsg{err: err, fav: fav, stream: stream, added: false}
		}

		msg := toggled(ctx, lib, &fav)

		msg.stream = stream

		return msg
	})
}

// ToggleAll marks several rows as favorites, or unmarks them all when each is one already, as the
// favorite key does on the tracks the user picked. The change reads what the rows are now from
// the favorites. It never acts on marks that are out of date.
//
// Parameters:
//   - subs: what the rows' favorites are made of.
//
// Returns:
//   - tea.Cmd: the change, whose outcome Land takes in, or nil while gofi keeps no favorites or no
//     row is given.
func (f *Favorites) ToggleAll(subs []favorites.Subject) tea.Cmd {
	lib, kept := f.lib, f.kept
	if lib == nil || len(subs) == 0 {
		return nil
	}

	// The change runs outside the update loop, on its own copy of the subjects.
	held := slices.Clone(subs)

	return f.run(func(ctx context.Context) tea.Msg {
		favs := make([]favorites.Favorite, 0, len(held))

		for i := range held {
			fav, err := favorites.Resolve(ctx, lib, kept, &held[i])
			if err != nil {
				return toggledAllMsg{err: err, favs: nil, added: false}
			}

			favs = append(favs, fav)
		}

		added, err := lib.Toggle(ctx, favs)

		return toggledAllMsg{err: err, favs: favs, added: added}
	})
}

// landAll takes in how a change of several rows went: their marks follow at once, the views that
// list the favorites list them again, and one toast counts the tracks that changed, or says they
// could not.
//
// Parameters:
//   - msg: how the change went.
//
// Returns:
//   - tea.Cmd: the asks for the toast and for the views to list the favorites again.
func (f *Favorites) landAll(msg *toggledAllMsg) tea.Cmd {
	if msg.err != nil {
		return ask.Ask(ask.ToastMsg{
			Err: msg.err, Title: favoriteFailedTitle, Body: ask.FailureBody(msg.err), Kind: ask.Error,
		})
	}

	for i := range msg.favs {
		f.marks.set(msg.favs[i].Key(), msg.added)
	}

	title := unfavoredTitle
	if msg.added {
		title = favoredTitle
	}

	return tea.Batch(ask.Ask(ask.ToastMsg{Err: nil, Title: title, Body: format.Tracks(len(msg.favs)), Kind: ask.Info}),
		ask.Ask(ask.ChangedMsg{Kind: changes.KindFavorites}))
}

// toggleFound marks a station the radio directory lists as a favorite, or unmarks it when it is
// one. A station the user does not keep, by its stream address, is added to the user's stations
// with what the directory lists of it and marked in one step. A station the user keeps already
// remains one whichever way the change goes. A name another station has already says so, as an
// add of it does.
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
		station, err := stations.Station{}, favorites.ErrNoStations
		if kept != nil {
			station, err = kept.Keep(ctx, &entry, details)
		}

		fav := favorites.FromStation(&station)

		switch {
		case errors.Is(err, stations.ErrExists):
			return ask.ToastMsg{Err: nil, Title: caption.StationKept, Body: entry.Name, Kind: ask.Info}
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
	added, err := lib.Toggle(ctx, []favorites.Favorite{*fav})

	return toggledMsg{err: err, fav: *fav, stream: "", added: added}
}
