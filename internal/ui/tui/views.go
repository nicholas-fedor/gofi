// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// runFunc turns work into a command that runs outside the update loop, under the context the
// model was made with, as [Model]'s run does.
type runFunc func(fn func(ctx context.Context) tea.Msg) tea.Cmd

// callFunc turns a controller call into a command that runs outside the update loop and
// reports its failure as an errMsg, as [Model.call] does.
type callFunc func(fn func(ctx context.Context) error) tea.Cmd

// runUnder returns the runFunc of work that runs under ctx.
//
// Parameters:
//   - ctx: the context the work runs under.
//
// Returns:
//   - runFunc: the runner.
func runUnder(ctx context.Context) runFunc {
	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(ctx) }
	}
}

// openTab opens a view of the compact and full layouts, and closes the album and playlist
// details, so the Albums and Playlists keys go back to their lists. A view that changes readies
// its state, as readyTab does.
//
// Parameters:
//   - next: the view to open.
//
// Returns:
//   - tea.Cmd: the command the view starts as it opens, or nil.
func (m *Model) openTab(next tab) tea.Cmd {
	m.view.detail, m.view.lists.detail = nil, nil

	if next == m.view.tab {
		return nil
	}

	m.view.tab = next

	return m.readyTab(next)
}

// readyTab readies the state of a view that opens: the Artists and Tracks views list the active
// source, from the top when it changed since they last showed, the Playlists view lists its
// source, the Queue view puts its cursor on the playing entry, the Radio view loads its stations
// the first time it opens, and the Sources view reads the details its cards show.
//
// Parameters:
//   - next: the view that opens.
//
// Returns:
//   - tea.Cmd: the command the view starts as it opens, or nil.
func (m *Model) readyTab(next tab) tea.Cmd {
	switch next {
	case tabArtists:
		return m.openArtists()
	case tabTracks:
		return m.openTracks()
	case tabQueue:
		m.view.queue.Open(&m.state)
	case tabRadio:
		return m.view.radio.Open()
	case tabSources:
		return m.view.sources.Open()
	case tabPlaylists:
		return m.openPlaylists()
	case tabAlbums:
		// The Albums view keeps its state while it is closed.
	default:
		// No other views exist.
	}

	return nil
}

// helpMsg handles the key presses of the help overlay: every key but ctrl+c while it shows, and
// the help key that opens it. The help key opens it over the compact and full layouts, unless
// the source or sort menu or the remove dialog of the Sources view is open, or the search input
// has focus, where the key types a question mark.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the overlay took the message, which starts no command.
func (m *Model) helpMsg(msg tea.Msg) bool {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return false
	}

	key := press.String()
	if !m.view.help.Open && (key != keymap.Help || !m.helpAllowed()) {
		return false
	}

	return m.view.help.Key(key)
}

// helpAllowed reports whether the help key opens the help overlay.
//
// Returns:
//   - bool: whether the layout browses and neither a menu, the remove dialog nor the search input
//     takes the key.
func (m *Model) helpAllowed() bool {
	vw := &m.view

	return layout.Browses(layout.For(m.width, m.height)) && !vw.menuOpen() && !vw.sources.Removing() &&
		!vw.search.Typing() && !m.radioTyping()
}

// press handles a key press outside the Search view. The keys of panel focus come first, then
// what covers the open tab of the compact and full layouts: the toasts, and the Now playing and
// Settings views. While one of
// those views shows, the keys it leaves are the global keys, which skip the tab it hides.
// Otherwise the open view takes the key when it binds keys the global keys also use, and the rest
// go to key.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) press(key string) tea.Cmd {
	if cmd, ok := m.focusKey(key); ok {
		return cmd
	}

	if cmd, ok := m.coverKey(key); ok {
		return cmd
	}

	if tabHidden(&m.view) {
		return m.key(key)
	}

	if cmd, ok := m.viewKey(key); ok {
		return cmd
	}

	return m.key(key)
}

// viewKey hands a key press to the open view before the global keys, for the views that bind
// keys they also use: the arrows move between the Artists view's columns and between the cards
// of the Albums grid rather than seek, n adds a source on the Sources view, whose remove dialog
// takes every key but ctrl+c, and the Radio view takes n to add a station rather than skip the
// track, ctrl+r to load its stations rather than refresh the active source, and the keys of
// Browse. The Albums tab and the Playlists view take the view toggle key, but not while their
// detail shows, and the Playlists view takes the keys that edit gofi's own lists, n among them.
// The source or sort menu, when open, and the mini layout take the key instead.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key.
func (m *Model) viewKey(key string) (tea.Cmd, bool) {
	if m.view.menuOpen() || !layout.Browses(layout.For(m.width, m.height)) {
		return nil, false
	}

	switch m.view.tab {
	case tabArtists:
		return m.view.artists.Key(key)
	case tabPlaylists:
		return m.playlistsViewKey(key)
	case tabAlbums:
		return m.albumsViewKey(key)
	case tabRadio:
		return m.radioKey(key)
	case tabSources:
		return m.view.sources.Key(key)
	case tabTracks, tabQueue:
		return nil, false
	default:
		return nil, false
	}
}

// gridKey hands a key press of the Playlists view to its grid: the view toggle key, and while the
// grid shows, the keys that move between its cards. The playlist detail, while it shows, takes the
// keys instead.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command that loads the playlists the grid shows, or nil.
//   - bool: whether the grid took the key.
func (m *Model) gridKey(key string) (tea.Cmd, bool) {
	lists := m.view.lists
	if lists.detail != nil {
		return nil, false
	}

	pages, ok := lists.grid.Key(key, lists.playlists, &lists.list)
	if ok {
		lists.follow(listRows(m.height))
	}

	return m.fetchPlaylists(pages), ok
}

// viewMsg handles the messages of the views other than the Search view: the artists, albums
// and tracks the Artists view asked for, the pages of the Tracks view, the tracks and the way back
// of the album and playlist details, the outcomes of the Sources view's calls, the changes they make to the
// source list, and the terminal's color depth and the covers the art tiles asked for.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was a view's to handle.
func (m *Model) viewMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.view.sources.Update(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.landWarm(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.view.detail.Update(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.albumsMsg(msg); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case playlistTracksMsg:
		m.landPlaylist(&msg)

		return nil, true
	case albumdetail.BackMsg:
		m.view.closeDetail()

		return nil, true
	default:
		if cmd, ok := m.sourcesAsk(msg); ok {
			return cmd, true
		}

		return m.otherViewMsg(msg)
	}
}

// otherViewMsg handles the messages of the Artists, Tracks, Now playing, Settings and Radio views,
// of the Radio view's Browse and of the art tiles, which viewMsg leaves: the artists, albums and
// tracks the Artists view asked for, what the Settings view read and wrote and what its sections
// ask for, the pages of the Tracks view, the stations the Radio view asked for, Browse's messages
// and the keys its search field takes, the
// scrobbler's reports, which the Now playing view shows, the outcome of keeping a theme, whose
// failure is logged, and the terminal's color depth and the covers the art tiles asked for. They
// arrive whether the views show or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Artists, Tracks, Now playing, Settings or Radio view's,
//     Browse's, or the art tiles'.
func (m *Model) otherViewMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.view.artists.Update(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.view.tracks.Update(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.settingsMsg(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.radioMsg(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.artMsg(msg); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case scrobbleStatusMsg:
		return m.scrobbled(&msg), true
	case settingsSavedMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not keep the theme")
		}

		return nil, true
	default:
		return nil, false
	}
}

// sourcesChanged takes in a change the Sources view made to the source list. The search asks
// the new list from its next query, and when the active source was removed, the album detail of
// one of its albums closes and the source that took its place is listed.
//
// Parameters:
//   - msg: the change.
//
// Returns:
//   - tea.Cmd: the commands for the new active source's first pages, or nil.
func (m *Model) sourcesChanged(msg sourcesview.ChangedMsg) tea.Cmd {
	if !msg.Switched {
		return nil
	}

	m.view.detail = nil
	m.view.albums.Show()

	return tea.Batch(m.view.albums.Load(), m.reopenTab())
}

// tabKey hands a key press to the open view of the compact and full layouts.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) tabKey(key string) tea.Cmd {
	switch m.view.tab {
	case tabAlbums:
		if m.view.detail != nil {
			cmd, _ := m.view.detail.Key(key)

			return cmd
		}

		return m.albumsKey(key)
	case tabPlaylists:
		if m.view.lists.detail != nil {
			cmd, _ := m.view.lists.detail.key(key)

			return cmd
		}

		return m.playlistKey(key)
	case tabTracks:
		return m.trackKey(key)
	case tabQueue:
		return m.queueKey(key)
	case tabArtists, tabRadio, tabSources:
		return nil
	default:
		return nil
	}
}
