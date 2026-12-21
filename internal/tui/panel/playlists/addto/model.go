// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

import (
	"context"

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

// Library is gofi's own playlists.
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
	// Fail shows the error toast for a failure, with what went wrong. The log key and a click on
	// the toast show the failure's entry in the log.
	Fail(err error, title string) tea.Cmd
}

// Deps is what the Add to playlist menu lists from, reports to, and drives outside itself.
type Deps struct {
	// Library is gofi's own playlists, or nil while gofi keeps none.
	Library Library
	// Run runs the listing and the add outside the update loop.
	Run ask.Run
	// Sources returns the source with a key and whether the TUI lists it, where the source's
	// browser loads an album's tracks.
	Sources func(key string) (source.Connection, bool)
	// Toasts shows the toasts that report the outcomes.
	Toasts Notifier
	// Log records the failures the toasts report.
	Log *zerolog.Logger
	// Changed returns the command that reports a library's change to the TUI. The views that show
	// that library then list it again.
	Changed func(kind changes.Kind) tea.Cmd
	// Covered reports whether another menu or a dialog shows, which the menu does not open over.
	Covered func() bool
}

// addRequest is what the Add to playlist menu adds, with the items it loads and what its outcome
// says of them.
type addRequest struct {
	// Load returns the items, such as an album's tracks once they load.
	Load func(ctx context.Context) ([]queue.Item, error)
	// Source is the key of the source every item comes from, or "" when they come from several.
	Source string
	// Title is the track's title, or the album's.
	Title string
	// Artist is the track's artist, or "".
	Artist string
	// Album reports whether the request adds an album, whose outcome counts the album's tracks.
	Album bool
	// Several reports whether the request adds several rows, such as the tracks the user picked,
	// whose outcome counts their tracks alone.
	Several bool
}

// entryKind says what an entry of the menu does.
type entryKind int

// entry is one entry of the menu, which the cursor can rest on.
type entry struct {
	// name is the playlist's name, or the copy of a row that creates one.
	name string
	// ref is the Ref of the server playlist the entry adds to, or "".
	ref string
	// kind is what the entry does.
	kind entryKind
}

// Menu is the Add to playlist menu, which hangs under the row under the cursor. It lists gofi's own
// playlists, then the playlists of the row's server that the user can add to, under the server's
// name, then the rows that create one.
//
// It adds the row's track, or an album with all its tracks, to the playlist chosen.
//
// It holds no lock, so only the update loop may use it.
type Menu struct {
	// lib is gofi's own playlists, or nil while gofi keeps none.
	lib Library
	// editor changes the playlists of the row's server, or is nil while the menu lists none.
	editor source.PlaylistEditor
	// run runs the listing and the add outside the update loop.
	run ask.Run
	// sources returns the source with a key, for an album's tracks and a server's playlists.
	sources func(key string) (source.Connection, bool)
	// toasts shows the toasts that report the outcomes.
	toasts Notifier
	// log records the failures the toasts report.
	log *zerolog.Logger
	// changed tells the TUI that the playlists changed after an add.
	changed func(kind changes.Kind) tea.Cmd
	// covered reports whether another menu or a dialog shows.
	covered func() bool
	// adding is what the menu adds.
	adding addRequest
	// server is the name of the row's server, which heads the server's playlists, or "" for a row
	// without one.
	server string
	// entries are the menu's entries, in its order.
	entries []entry
	// cursor is the place of the highlighted entry.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// What the menu's entries do.
const (
	// addOwn adds to one of gofi's own playlists.
	addOwn entryKind = iota + 1
	// addServer adds to one of the row's server's playlists.
	addServer
	// newOwn creates one of gofi's own playlists and adds to it.
	newOwn
	// newServer creates a playlist on the row's server with what the menu adds.
	newServer
)

// The menu's server section.
const (
	// newOnCopy starts the row that creates a playlist on the row's server, before the server's
	// name.
	newOnCopy = "+ New on "
	// listPage is how many of a server's playlists one request of the menu's listing reads.
	listPage = 500
)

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
		lib: deps.Library, editor: nil, run: deps.Run, sources: deps.Sources, toasts: deps.Toasts, log: deps.Log,
		changed: deps.Changed, covered: deps.Covered,
		adding: addRequest{Load: nil, Source: "", Title: "", Artist: "", Album: false, Several: false},
		server: "", entries: nil, cursor: 0, open: false,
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

// show opens the menu on the playlists a listing gave, with the cursor on the first entry.
//
// Parameters:
//   - msg: the listing.
func (m *Menu) show(msg *listedMsg) {
	m.adding, m.editor, m.server, m.cursor, m.open = msg.Request, msg.Editor, msg.Server, 0, true
	m.entries = m.entries[:0]

	for _, name := range msg.Names {
		m.entries = append(m.entries, entry{name: name, ref: "", kind: addOwn})
	}

	for i := range msg.Lists {
		m.entries = append(m.entries, entry{name: msg.Lists[i].Title, ref: msg.Lists[i].Ref, kind: addServer})
	}

	if m.lib != nil {
		m.entries = append(m.entries, entry{name: NewPlaylistCopy, ref: "", kind: newOwn})
	}

	if msg.Editor != nil {
		m.entries = append(m.entries, entry{name: newOnCopy + msg.Server, ref: "", kind: newServer})
	}
}

// body says what a request added, for its outcome. That is a track's title and artist, an album's
// title and how many of its tracks joined, or how many tracks several rows added.
//
// Parameters:
//   - count: how many items were added.
//
// Returns:
//   - string: the body, such as Teardrop · Massive Attack, Mezzanine · 11 tracks, or 4 tracks.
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
