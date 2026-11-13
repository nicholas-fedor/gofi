// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// AddRequest is what the Add to playlist menu adds: the items it loads, and what its outcome says
// of them.
type AddRequest struct {
	// Load returns the items, such as an album's tracks once they load.
	Load func(ctx context.Context) ([]queue.Item, error)
	// Title is the track's title, or the album's.
	Title string
	// Artist is the track's artist, or "".
	Artist string
	// Album reports whether the request adds an album, whose outcome counts its tracks.
	Album bool
}

// AddTo is the Add to playlist menu, which hangs under the row under the cursor and lists gofi's
// own playlists, then the row that creates one. It adds the row's track, or an album with all its
// tracks, to the playlist chosen.
//
// It holds no lock, so only the update loop may use it.
type AddTo struct {
	// lib is gofi's own playlists, or nil while gofi keeps none.
	lib Library
	// run runs the listing and the add outside the update loop.
	run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// request is what the menu adds.
	request AddRequest
	// names are the names of gofi's own playlists, as they list.
	names []string
	// cursor is the position of the highlighted row, len(names) for the row that creates one.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// ListedMsg delivers the names of gofi's own playlists, which the caller opens the Add to playlist
// menu on with [AddTo.Show] while nothing else covers the screen.
type ListedMsg struct {
	// Err is why the playlists could not be listed, or nil.
	Err error
	// Request is what the menu adds.
	Request AddRequest
	// Names are the playlists' names.
	Names []string
}

// AddedMsg reports how adding to one of gofi's own playlists went, which the caller reports and
// follows by listing gofi's own playlists again.
type AddedMsg struct {
	// Err is why nothing was added, or nil.
	Err error
	// Name is the playlist's name.
	Name string
	// Body says what was added, such as Mezzanine · 11 tracks.
	Body string
}

// NewAddTo returns the Add to playlist menu, closed.
//
// Parameters:
//   - lib: gofi's own playlists, or nil while gofi keeps none.
//   - run: runs the listing and the add outside the update loop.
//
// Returns:
//   - AddTo: the menu.
func NewAddTo(lib Library, run func(fn func(ctx context.Context) tea.Msg) tea.Cmd) AddTo {
	return AddTo{
		lib: lib, run: run, request: AddRequest{Load: nil, Title: "", Artist: "", Album: false}, names: nil,
		cursor: 0, open: false,
	}
}

// Add adds what a request names to one of gofi's own playlists, outside the update loop.
//
// Parameters:
//   - name: the playlist's name.
//   - request: what to add.
//
// Returns:
//   - tea.Cmd: the add, which delivers an AddedMsg, or nil while gofi keeps no playlists.
func (a *AddTo) Add(name string, request AddRequest) tea.Cmd {
	lib := a.lib
	if lib == nil {
		return nil
	}

	return a.run(func(ctx context.Context) tea.Msg {
		items, err := request.Load(ctx)
		if err != nil {
			return AddedMsg{Err: err, Name: name, Body: ""}
		}

		added, err := lib.Add(ctx, name, items)
		if err != nil {
			return AddedMsg{Err: fmt.Errorf("add to playlist: %w", err), Name: name, Body: ""}
		}

		return AddedMsg{Err: nil, Name: added.Playlist.Name, Body: request.body(len(items))}
	})
}

// Ask lists gofi's own playlists for a request, which the menu opens on once they have listed.
//
// Parameters:
//   - request: what the menu adds.
//
// Returns:
//   - tea.Cmd: the listing, which delivers a ListedMsg, or nil while gofi keeps no playlists.
func (a *AddTo) Ask(request AddRequest) tea.Cmd {
	lib := a.lib
	if lib == nil {
		return nil
	}

	return a.run(func(ctx context.Context) tea.Msg {
		all, err := lib.List(ctx)
		if err != nil {
			return ListedMsg{Err: fmt.Errorf("list playlists: %w", err), Request: request, Names: nil}
		}

		names := make([]string, 0, len(all))
		for i := range all {
			names = append(names, all[i].Name)
		}

		return ListedMsg{Err: nil, Request: request, Names: names}
	})
}

// Close closes the menu.
func (a *AddTo) Close() {
	a.open = false
}

// Cursor returns the row under the menu's cursor.
//
// Returns:
//   - int: the row's place, len of the names for the row that creates a playlist.
func (a *AddTo) Cursor() int {
	return a.cursor
}

// Key handles a key press while the menu is open. The movement keys move the cursor. Enter adds
// to the playlist under it. On the row that creates a playlist, enter asks for the New playlist
// dialog, which adds to the playlist it creates. Esc or the menu's key closes the menu. The quit
// keys still quit, and every other key does nothing until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the add, the ask, tea.Quit for a quit key, or nil.
func (a *AddTo) Key(key string) tea.Cmd {
	switch key {
	case keymap.Close, keymap.Quit:
		return tea.Quit
	case keymap.Up, keymap.ListUp, keymap.Down, keymap.ListDown:
		a.cursor = paging.Moved(a.cursor, len(a.names)+1, 0, key)
	case keymap.Enter:
		a.open = false

		if a.cursor >= len(a.names) {
			request := a.request

			return ask.Ask(ask.NewPlaylistMsg{Then: func(name string) tea.Cmd { return a.Add(name, request) }})
		}

		return a.Add(a.names[a.cursor], a.request)
	case keymap.Esc, keymap.AddTo, keymap.AddToShift:
		a.open = false
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}

// Pick chooses the row at an index, as enter does with the cursor on it.
//
// Parameters:
//   - index: the row's place, len of the names for the row that creates a playlist.
//
// Returns:
//   - tea.Cmd: the add or the ask, or nil.
func (a *AddTo) Pick(index int) tea.Cmd {
	a.cursor = index

	return a.Key(keymap.Enter)
}

// Request returns what the menu adds.
//
// Returns:
//   - AddRequest: the request.
func (a *AddTo) Request() AddRequest {
	return a.request
}

// Show opens the menu on the names of gofi's own playlists a listing gave, with the cursor on the
// first.
//
// Parameters:
//   - msg: the listing.
func (a *AddTo) Show(msg *ListedMsg) {
	a.request, a.names, a.cursor, a.open = msg.Request, msg.Names, 0, true
}

// Showing reports whether the menu shows.
//
// Returns:
//   - bool: whether it does.
func (a *AddTo) Showing() bool {
	return a.open
}

// body says what a request added, for its outcome: a track's title and artist, or an album's
// title and how many of its tracks joined.
//
// Parameters:
//   - count: how many items were added.
//
// Returns:
//   - string: the body, such as Teardrop · Massive Attack or Mezzanine · 11 tracks.
func (r *AddRequest) body(count int) string {
	if r.Album {
		return format.Join(r.Title, format.Tracks(count))
	}

	return format.Join(r.Title, r.Artist)
}
