// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
)

// searchSourceSet is the source set as the Search view asks and reports to it.
type searchSourceSet struct {
	// set is the source set.
	set *sourceSet
}

// searchAsker asks the sources of a search through [search.Ask], each within
// [search.DefaultTimeout].
type searchAsker struct{}

// The source set and the asker serve the Search view.
var (
	_ searchview.Lineup = searchSourceSet{set: nil}
	_ searchview.Asker  = searchAsker{}
)

// Generation returns the context and number of the source set's current generation.
//
// Returns:
//   - [context.Context]: the generation's context.
//   - uint64: the generation.
func (l searchSourceSet) Generation() (context.Context, uint64) {
	return l.set.generation()
}

// Participants returns every source as a search participant, in display order.
//
// Returns:
//   - []search.Participant: the participants, in a new slice.
func (l searchSourceSet) Participants() []search.Participant {
	return l.set.participants()
}

// Report sets the status of a source from the outcome of a call made in a generation.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l searchSourceSet) Report(gen uint64, key string, err error) {
	l.set.report(gen, key, err)
}

// Ask asks one source within its timeout.
//
// Parameters:
//   - ctx: bounds the request.
//   - target: the source to ask.
//   - query: the search text.
//   - limit: the most matches of each kind.
//
// Returns:
//   - search.Answer: the source's answer.
func (searchAsker) Ask(ctx context.Context, target search.Participant, query string, limit int) search.Answer {
	return search.Ask(ctx, target.Searcher, query, limit, search.DefaultTimeout)
}

// newSearchView returns the Search view of a model: it asks the model's sources, reports to
// them, and plays and adds tracks through the model's controller.
//
// Parameters:
//   - ctx: the root context, which the search works under.
//   - model: the model.
//
// Returns:
//   - *searchview.State: the view, closed.
func newSearchView(ctx context.Context, model *Model) *searchview.State {
	return searchview.New(ctx, searchview.Deps{
		Lineup: searchSourceSet{set: model.lineup}, Asker: searchAsker{}, Ctrl: model.ctrl,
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
	marks := &vw.marks
	look := searchview.Look{
		Album: func(album *sources.Album) bool { return marks.is(albumMark(album)) },
		Track: func(track *sources.Track) bool { return marks.track(track) },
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

// foundAlbum loads the tracks of an album a search found from the album's own source, which
// need not be the active one, and hands them to fn.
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

// searchMsg handles the messages of the Search view: the debounce ticks and the answers, which
// arrive whether the view shows or not, what it asks of the model, and the keys and pastes it
// takes while it shows. A paste the input does not take goes to Browse.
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

// searchAsk does what the Search view asks: it loads an album's or a playlist's tracks from
// their own source and plays them or adds them to the queue, opens an artist's albums, or loads
// what the tab under the view shows once the view has closed.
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
	case searchview.ArtistAskMsg:
		return m.openArtist(&msg.Artist), true
	case searchview.ClosedMsg:
		return m.view.albums.Load(), true
	default:
		return nil, false
	}
}

// searchClick hands a click to the Search view when it hit one of the view's zones.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the Search view's.
func (m *Model) searchClick(tag any) (tea.Cmd, bool) {
	return m.view.search.Click(tag)
}

// searchDoubleClick hands a double-click to the Search view when it hit one of the view's rows.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the Search view opens.
func (m *Model) searchDoubleClick(tag any) (tea.Cmd, bool) {
	return m.view.search.DoubleClick(tag)
}

// searchScroll hands a step of the wheel to the Search view when it turned over one of the
// view's rows.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the Search view scrolls.
func (m *Model) searchScroll(tag any, key string) (tea.Cmd, bool) {
	return m.view.search.Scroll(tag, key)
}

// foundAction returns what to do with the tracks of an album or a playlist the Search view
// found.
//
// Parameters:
//   - action: what the view asks.
//
// Returns:
//   - albumAction: addAll for [searchview.ActionQueue], and playAll otherwise.
func foundAction(action searchview.Action) albumAction {
	if action == searchview.ActionQueue {
		return addAll
	}

	return playAll
}
