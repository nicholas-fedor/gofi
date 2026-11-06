// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// playlistsChangedMsg reports that a command changed gofi's own playlists, such as gofi playlist
// add over the socket. The Playlists view then lists them again while it shows them.
type playlistsChangedMsg struct{}

// historyChangedMsg reports that the history changed, because a play counted or gofi history clear
// cleared it. An open Recently played detail then lists the plays again.
type historyChangedMsg struct{}

// ownName is what the Playlists view's source picker and source menu call gofi's own playlists,
// which no board shows.
const ownName = source.PlaylistsKey

// The lineup serves the Playlists view.

// newPlaylistsView returns the Playlists view of a model. The view lists the sources the model's
// source set offers it, under the model's root context. It edits the model's own playlists and
// shows the rows of its built-in lists. It plays through the model's controller. It names the
// rows' sources as the sidebar does.
//
// Parameters:
//   - model: the model.
//   - lists: gofi's own lists, which the own source lists, or nil while gofi keeps none.
//
// Returns:
//   - *playlistsview.State: the view, before it lists a source.
func newPlaylistsView(model *Model, lists *library.Lists) *playlistsview.State {
	var builtins playlistsview.Builtins

	if lists != nil {
		builtins = lists
	}

	return playlistsview.New(playlistsview.Deps{
		Parent:     model.ctx,
		Lineup:     viewLineup{lineup: model.lineup, kind: kindPlaylists},
		Ctrl:       model.ctrl,
		Library:    ownLibrary(&model.opts),
		Builtins:   builtins,
		Sources:    model.playlistSources,
		Call:       model.call,
		Run:        model.run,
		Load:       model.loadPlaylistItems,
		Gone:       model.unavailable,
		Now:        func() time.Time { return model.view.now() },
		SourceName: func(key string) string { return sidebarName(model.view.lineup, key) },
		Log:        &model.log,
	})
}

// ownLibrary returns gofi's own playlists as the Playlists view and the Add to playlist menu edit
// them.
//
// Parameters:
//   - opts: the model's options.
//
// Returns:
//   - playlistsview.Library: the playlists, or nil while gofi keeps none.
//
//nolint:ireturn // A missing library must reach the view as a nil interface.
func ownLibrary(opts *modelOptions) playlistsview.Library {
	if opts.Playlists == nil {
		return nil
	}

	return opts.Playlists
}

// ownLists returns gofi's own lists: Favorites and Recently played while gofi keeps them, and the
// user's playlists.
//
// Parameters:
//   - opts: gofi's own playlists, or nil for none, and the favorites and the plays.
//
// Returns:
//   - *library.Lists: the lists, or nil without playlists.
func ownLists(opts *modelOptions) *library.Lists {
	if opts.Playlists == nil {
		return nil
	}

	return library.NewLists(opts.Playlists, opts.Favorites, opts.History)
}

// ownSource returns the source of gofi's own playlists, which the Playlists view lists first. It
// lists playlists alone, as lists lists them. It is always there, and has no covers.
//
// Parameters:
//   - lists: gofi's own lists, or nil for none.
//
// Returns:
//   - *source.Connection: the source, or nil without playlists.
func ownSource(lists *library.Lists) *source.Connection {
	if lists == nil {
		return nil
	}

	return &source.Connection{
		Browser: nil, Lists: lists, Searcher: nil, Link: nil, Art: nil,
		Artists: nil,
		Tracks:  nil, Open: nil, Seek: nil, Warm: nil, Report: nil, Live: false, Avail: nil, Refresh: nil, Test: nil,
		Err: nil,
		Key: source.PlaylistsKey, Name: ownName, Kind: source.PlaylistsKey, Host: "", Sorts: nil,
		Status: source.StatusConnected, InSearch: false, PlaylistsOnly: true,
	}
}

// playlistSources returns the sources the Playlists view lists, in the order of its source menu.
//
// Returns:
//   - []playlistsview.Source: the sources.
func (m *Model) playlistSources() []playlistsview.Source {
	listed := m.lineup.playlistSources()
	offered := make([]playlistsview.Source, 0, len(listed))

	for i := range listed {
		src := &listed[i]

		offered = append(offered, playlistsview.Source{Lists: src.Lists, Warm: src.Warm, Key: src.Key, Name: src.Name})
	}

	return offered
}

// loadPlaylistItems loads a playlist's tracks with items and hands them to act, outside the update
// loop, as the tracks of an album load. The outcome comes back as a tracksMsg for the source
// with key in generation gen, which names the playlist when its tracks do not load.
//
// Parameters:
//   - key: the key of the source the tracks come from.
//   - gen: the generation the key was pressed in.
//   - items: loads the tracks as queue items.
//   - act: hands the items to the controller.
//
// Returns:
//   - tea.Cmd: the command.
func (m *Model) loadPlaylistItems(
	key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
	act func(ctx context.Context, items []playback.Item) error,
) tea.Cmd {
	return m.run(func(ctx context.Context) tea.Msg {
		loaded, err := items(ctx)
		if err != nil {
			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: true}
		}

		return tracksMsg{loadErr: nil, playErr: act(ctx, loaded), key: key, gen: gen, playlist: true}
	})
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
	listed := playlistsview.Source{Lists: src.Lists, Warm: src.Warm, Key: src.Key, Name: src.Name}

	return m.view.lists.LoadFrom(&listed, ref, func(ctx context.Context, items []playback.Item) error {
		return fn(ctx, ctrl, items)
	})
}

// playlistsMsg handles the messages of the Playlists view and of the Add to playlist menu. They
// carry the view's pages and tracks and the outcomes of the changes. They also carry the view's
// asks for the dialogs that name, rename and delete a playlist, and for what a row of Favorites or
// Recently played opens.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Playlists view's or the menu's.
func (m *Model) playlistsMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.view.lists.Update(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.favoritesAsk(msg); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case playlistsview.CreateAskMsg:
		m.openNewPlaylist(msg.Request)
	case playlistsview.RenameAskMsg:
		m.openRename(msg.Name)
	case playlistsview.DeleteAskMsg:
		m.openDelete(&msg.Playlist)
	case playlistsview.EditedMsg:
		return m.landEdited(&msg), true
	default:
		return m.addToMsg(msg)
	}

	return nil, true
}

// playlistsViewKey hands a key press of the Playlists view to the view before the global keys:
// the keys that edit gofi's own lists, the keys of Favorites and Recently played, and the grid's.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key.
func (m *Model) playlistsViewKey(key string) (tea.Cmd, bool) {
	return m.view.lists.ViewKey(key)
}

// playlistsChanged lists gofi's own playlists again while the Playlists view lists them. It runs
// after a command or the TUI changed them, or after the favorites or the plays changed.
//
// Returns:
//   - tea.Cmd: the commands that list them again, or nil.
func (m *Model) playlistsChanged() tea.Cmd {
	return m.view.lists.Changed()
}

// drawPlaylistsTab draws the panel of the Playlists view. While a playlist's detail is open, it
// draws the detail with the playlist's thumbnail. Otherwise it draws the list or the grid with the
// source and sort pickers in its top border. The source menu goes over it while that menu is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing playlist or track.
//   - vw: the TUI state, which holds the view, the menus, the covers and the marks.
//   - pal: the styles to draw with.
func drawPlaylistsTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	bg := pal.Theme.Color(theme.Background)
	look := playlistsview.Look{
		Favorites: &vw.marks,
		Cover: func(album *media.Album) *artwork.Tile {
			return vw.artwork.Cover(album.Source, album.Ref, grid.CardTile(), bg)
		},
		DetailCover: nil,
		Menus:       playlistsMenus(vw, area.Width, pal),
	}

	if album, ok := vw.lists.Opened(); ok {
		look.DetailCover = vw.artwork.Cover(album.Source, album.Ref, detail.Tile(), bg)
	}

	spec, listed := playlistsview.Draw(cv, area, st, vw.lists, &look, pal)
	if !listed {
		return
	}

	markSourcePicker(cv, area, &spec)

	if vw.menu.open {
		drawSourceMenu(cv, area, menu.SourceCol(area, spec.Menus), &vw.menu, pal)
	}
}

// playlistsMenus returns the pickers in the Playlists panel's top border: the source picker and the
// sort picker. The sort picker names the one order playlists list in, which is the order their
// source keeps them in. A wide panel shows the pickers' names.
//
// Parameters:
//   - vw: the TUI state, which holds the view and the source menu.
//   - width: the width of the panel, including its border.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the pickers.
func playlistsMenus(vw *view, width int, pal *style.Palette) []style.Segment {
	return vw.bar().Segments(vw.lists.SourceName(), caption.SortName(media.SortAdded), width, pal)
}

// playlistsClick hands a click to the Playlists view when it hit one of the view's zones, or of
// its detail's, on the Playlists tab.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the Playlists view's.
func (m *Model) playlistsClick(tag any) (tea.Cmd, bool) {
	if m.view.tab != tabPlaylists {
		return nil, false
	}

	return m.view.lists.Click(tag)
}

// playlistsDoubleClick hands a double-click to the Playlists view when it hit one of its rows or
// cards, or a track of its detail, on the Playlists tab.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the Playlists view opens.
func (m *Model) playlistsDoubleClick(tag any) (tea.Cmd, bool) {
	if m.view.tab != tabPlaylists {
		return nil, false
	}

	return m.view.lists.DoubleClick(tag)
}

// playlistsScroll hands a step of the wheel to the Playlists view when it turned over one of its
// rows or cards, or a track of its detail, on the Playlists tab.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the Playlists view scrolls.
func (m *Model) playlistsScroll(tag any, key string) (tea.Cmd, bool) {
	if m.view.tab != tabPlaylists {
		return nil, false
	}

	return m.view.lists.Scroll(tag, key)
}
