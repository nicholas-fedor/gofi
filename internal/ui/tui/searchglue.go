// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
)

// searchAsker asks the sources of a search through [search.Ask], each within
// [search.DefaultTimeout].
type searchAsker struct{}

// The lineup and the asker serve the Search view.
var (
	_ searchview.Asker = searchAsker{}
)

// Ask asks one source within its timeout.
//
// Parameters:
//   - ctx: bounds the request.
//   - target: the source to ask.
//   - query: the search text.
//   - kind: the kind of match asked for, or [media.KindAll] for every kind.
//   - limit: the most matches of each kind.
//
// Returns:
//   - search.Answer: the source's answer.
func (searchAsker) Ask(
	ctx context.Context, target search.Participant, query string, kind media.Kind, limit int,
) search.Answer {
	return search.Ask(ctx, target.Searcher, query, kind, limit, search.DefaultTimeout)
}

// newSearchView returns the Search view of a model. The view asks the model's sources and reports
// to them. It plays and adds tracks through the model's controller.
//
// Parameters:
//   - ctx: the root context, which the search works under.
//   - model: the model.
//
// Returns:
//   - *searchview.State: the view, closed.
func newSearchView(ctx context.Context, model *Model) *searchview.State {
	return searchview.New(ctx, searchview.Deps{
		Lineup: viewLineup{lineup: model.lineup, kind: kindAlbums}, Asker: searchAsker{}, Ctrl: model.ctrl,
		Gone: model.unavailable, Call: model.call, Log: &model.log,
	})
}

// drawSearchTab draws the Search view's panel, with the favorite albums and tracks marked.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - vw: the TUI state, which holds the view and the marks.
//   - pal: the styles to draw with.
func drawSearchTab(cv *canvas.Canvas, area *layout.Rect, vw *view, pal *style.Palette) {
	look := searchview.Look{
		Album: vw.marks.Album,
		Track: vw.marks.Track,
	}

	searchview.Draw(cv, area, vw.search, &look, pal)
}

// openSearch shows the Search view over the open tab, with the input in focus.
func (m *Model) openSearch() {
	m.view.search.Open(searchRows(m.height))
}

// closeSearch stops the search and goes back to the tab the Search view showed over.
//
// Returns:
//   - tea.Cmd: the commands for the albums that tab may now show, or nil.
func (m *Model) closeSearch() tea.Cmd {
	m.view.search.Close()

	return m.view.albums.Load()
}

// foundAlbum loads the tracks of an album a search found from the album's own source and hands them
// to fn. That source need not be the active one.
//
// Parameters:
//   - key: the key of the album's source.
//   - ref: the Ref of the album.
//   - fn: what to do with the album's tracks.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg, or nil when no source has key.
func (m *Model) foundAlbum(key, ref string, fn albumAction) tea.Cmd {
	src, ok := m.lineup.byKey(key)
	if !ok {
		return nil
	}

	return m.loadAlbum(&src, ref, fn)
}

// searchMsg handles the messages of the Search view. The debounce ticks and the answers arrive
// whether the view shows or not. The view's asks of the model come as messages too, and so do the
// keys and pastes it takes while it shows. A paste the input does not take goes to Browse.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Search view's to handle.
func (m *Model) searchMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.view.search.Update(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.searchAsk(msg); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case tea.PasteMsg:
		if cmd, ok := m.view.search.Paste(msg.Content); ok {
			return cmd, true
		}

		return m.radioPaste(msg.Content), true
	case tea.KeyPressMsg:
		if !m.view.search.Showing() {
			return nil, false
		}

		return m.searchKey(msg), true
	default:
		return nil, false
	}
}

// searchAsk does what the Search view asks. It loads an album's or a playlist's tracks from their
// own source and plays them or adds them to the queue. It opens an artist's albums. Once the view
// has closed, it loads what the tab under the view shows.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks or the albums, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) searchAsk(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case searchview.AlbumAskMsg:
		return m.foundAlbum(msg.Album.Source, msg.Album.Ref, foundAction(msg.Action)), true
	case searchview.PlaylistAskMsg:
		return m.foundPlaylist(msg.Playlist.Source, msg.Playlist.Ref, foundAction(msg.Action)), true
	case searchview.ClosedMsg:
		return m.view.albums.Load(), true
	default:
		return nil, false
	}
}

// foundAction returns what to do with the tracks of an album or a playlist the Search view
// found.
//
// Parameters:
//   - action: what the view asks.
//
// Returns:
//   - albumAction: appending the tracks to the queue for [searchview.ActionQueue], and otherwise
//     playing them in place of the queue.
func foundAction(action searchview.Action) albumAction {
	if action == searchview.ActionQueue {
		return addAll
	}

	return playAll
}

// foundPlaylist loads the tracks of a playlist a search found from the playlist's own source and
// hands them to fn. That source need not be the active one.
//
// Parameters:
//   - key: the key of the playlist's source.
//   - ref: the Ref of the playlist.
//   - fn: what to do with the playlist's tracks.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg, or nil when no source has key or it
//     lists no playlists.
func (m *Model) foundPlaylist(key, ref string, fn albumAction) tea.Cmd {
	src, ok := m.lineup.byKey(key)
	if !ok {
		return nil
	}

	ctrl := m.ctrl
	listed := playlistsview.Source{
		Lists: src.Lists, Warm: src.Warm, Refresh: src.Refresh, Key: src.Key, Name: src.Name, Count: 0,
		Status: src.Status, Counted: false,
	}

	return m.view.lists.LoadFrom(&listed, ref, func(ctx context.Context, items []playback.Item) error {
		return fn(ctx, ctrl, items)
	})
}
