// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Library is gofi's own playlists, as the Add to playlist menu lists them and adds to them.
type Library interface {
	// List returns every playlist in an order, one of [playlists.Sorts].
	List(ctx context.Context, order catalog.PlaylistSort) ([]playlists.Playlist, error)
	// Add appends items to a playlist.
	Add(ctx context.Context, name string, items []queue.Item) (playlists.Added, error)
}

// Notifier shows the toasts that report how the menu went.
type Notifier interface {
	// Push shows a toast and returns the command that dismisses it once its time is up.
	Push(kind ask.Kind, title, body string) tea.Cmd
}

// Deps is what the Add to playlist menu lists from, reports to and drives outside itself.
type Deps struct {
	// Library is gofi's own playlists, or nil while gofi keeps none.
	Library Library
	// Run runs the listing and the add outside the update loop.
	Run ask.Run
	// Sources returns the source with a key, whose browser loads an album's tracks, and whether the
	// TUI lists it.
	Sources func(key string) (source.Connection, bool)
	// Toasts shows the toasts that report the outcomes.
	Toasts Notifier
	// Log records the failures the toasts point at.
	Log *zerolog.Logger
	// Changed returns the command that reports a library's change to the TUI. The views that show
	// that library then list it again.
	Changed func(kind changes.Kind) tea.Cmd
	// Covered reports whether another menu or a dialog shows, which the menu does not open over.
	Covered func() bool
}

// addRequest is what the Add to playlist menu adds: the items it loads, and what its outcome says
// of them.
type addRequest struct {
	// Load returns the items, such as an album's tracks once they load.
	Load func(ctx context.Context) ([]queue.Item, error)
	// Title is the track's title, or the album's.
	Title string
	// Artist is the track's artist, or "".
	Artist string
	// Album reports whether the request adds an album, whose outcome counts its tracks.
	Album bool
	// Several reports whether the request adds several rows, such as the tracks the user picked,
	// whose outcome counts their tracks alone.
	Several bool
}

// Menu is the Add to playlist menu, which hangs under the row under the cursor and lists gofi's own
// playlists, then the row that creates one.
//
// It adds the row's track, or an album with all its tracks, to the playlist chosen.
//
// It holds no lock, so only the update loop may use it.
type Menu struct {
	// lib is gofi's own playlists, or nil while gofi keeps none.
	lib Library
	// run runs the listing and the add outside the update loop.
	run ask.Run
	// sources returns the source with a key, for an album's tracks.
	sources func(key string) (source.Connection, bool)
	// toasts shows the toasts that report the outcomes.
	toasts Notifier
	// log records the failures the toasts point at.
	log *zerolog.Logger
	// changed tells the TUI that gofi's own playlists changed after an add.
	changed func(kind changes.Kind) tea.Cmd
	// covered reports whether another menu or a dialog shows.
	covered func() bool
	// adding is what the menu adds.
	adding addRequest
	// names are the names of gofi's own playlists, as they list.
	names []string
	// cursor is the position of the highlighted row, len(names) for the row that creates one.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// listedMsg delivers the names of gofi's own playlists, which the Add to playlist menu opens on
// while nothing else covers the screen.
type listedMsg struct {
	// Err is why the playlists could not be listed, or nil.
	Err error
	// Request is what the menu adds.
	Request addRequest
	// Names are the playlists' names.
	Names []string
}

// addedMsg reports how adding to one of gofi's own playlists went, which the menu reports and
// follows by having gofi's own playlists listed again.
type addedMsg struct {
	// Err is why nothing was added, or nil.
	Err error
	// Name is the playlist's name.
	Name string
	// Body says what was added, such as Mezzanine · 11 tracks.
	Body string
}

// New returns the Add to playlist menu, closed.
//
// Parameters:
//   - deps: gofi's own playlists, how the menu's work runs, the sources, the toasts, the log, how
//     a change is told, and what covers the screen.
//
// Returns:
//   - *Menu: the menu.
func New(deps Deps) *Menu {
	return &Menu{
		lib: deps.Library, run: deps.Run, sources: deps.Sources, toasts: deps.Toasts, log: deps.Log,
		changed: deps.Changed, covered: deps.Covered,
		adding: addRequest{Load: nil, Title: "", Artist: "", Album: false, Several: false},
		names:  nil, cursor: 0, open: false,
	}
}

// Close closes the menu.
func (m *Menu) Close() {
	m.open = false
}

// Showing reports whether the menu shows.
//
// Returns:
//   - bool: whether it does.
func (m *Menu) Showing() bool {
	return m.open
}

// add adds what a request names to one of gofi's own playlists, outside the update loop.
//
// Parameters:
//   - name: the playlist's name.
//   - request: what to add.
//
// Returns:
//   - tea.Cmd: the add, which delivers an addedMsg, or nil while gofi keeps no playlists.
func (m *Menu) add(name string, request addRequest) tea.Cmd {
	lib := m.lib
	if lib == nil {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		items, err := request.Load(ctx)
		if err != nil {
			return addedMsg{Err: err, Name: name, Body: ""}
		}

		added, err := lib.Add(ctx, name, items)
		if err != nil {
			return addedMsg{Err: fmt.Errorf("add to playlist: %w", err), Name: name, Body: ""}
		}

		return addedMsg{Err: nil, Name: added.Playlist.Name, Body: request.body(len(items))}
	})
}

// ask lists gofi's own playlists for a request, which the menu opens on once they have listed.
//
// Parameters:
//   - request: what the menu adds.
//
// Returns:
//   - tea.Cmd: the listing, which delivers the playlists' names, or nil while gofi keeps no playlists.
func (m *Menu) ask(request addRequest) tea.Cmd {
	lib := m.lib
	if lib == nil {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		all, err := lib.List(ctx, playlists.DefaultSort)
		if err != nil {
			return listedMsg{Err: fmt.Errorf("list playlists: %w", err), Request: request, Names: nil}
		}

		names := make([]string, 0, len(all))
		for i := range all {
			names = append(names, all[i].Name)
		}

		return listedMsg{Err: nil, Request: request, Names: names}
	})
}

// show opens the menu on the names of gofi's own playlists a listing gave, with the cursor on the
// first.
//
// Parameters:
//   - msg: the listing.
func (m *Menu) show(msg *listedMsg) {
	m.adding, m.names, m.cursor, m.open = msg.Request, msg.Names, 0, true
}

// body says what a request added, for its outcome: a track's title and artist, an album's title
// and how many of its tracks joined, or how many tracks several rows added.
//
// Parameters:
//   - count: how many items were added.
//
// Returns:
//   - string: the body, such as Teardrop · Massive Attack, Mezzanine · 11 tracks or 4 tracks.
func (r *addRequest) body(count int) string {
	switch {
	case r.Several:
		return format.Tracks(count)
	case r.Album:
		return format.Join(r.Title, format.Tracks(count))
	default:
		// One track names itself.
	}

	return format.Join(r.Title, r.Artist)
}
