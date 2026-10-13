// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// queuer is the part of the playback controller that plays and adds items, which the Radio and
// Tracks views drive.
type queuer interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []playback.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []playback.Item) error
}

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
	m.view.shelf.detail, m.view.lists.shelf.detail = nil, nil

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
		return m.view.artists.open()
	case tabTracks:
		return m.view.tracks.open()
	case tabQueue:
		m.view.queue.open(&m.state)
	case tabRadio:
		if !m.view.radio.loaded {
			return m.view.radio.load()
		}
	case tabSources:
		return m.view.sources.open()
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
	if !m.view.help.open && (key != helpKey || !m.helpAllowed()) {
		return false
	}

	return m.view.help.key(key)
}

// helpAllowed reports whether the help key opens the help overlay.
//
// Returns:
//   - bool: whether the layout browses and neither a menu, the remove dialog nor the search input
//     takes the key.
func (m *Model) helpAllowed() bool {
	vw := &m.view

	return browses(modeFor(m.width, m.height)) && !vw.menuOpen() && vw.sources.removing == "" &&
		(!vw.searching || !vw.typing) && !m.radioTyping()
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

	if covers(&m.view) {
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
// detail shows. The source or sort menu, when open, and the mini layout take the key instead.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key.
func (m *Model) viewKey(key string) (tea.Cmd, bool) {
	if m.view.menuOpen() || !browses(modeFor(m.width, m.height)) {
		return nil, false
	}

	switch m.view.tab {
	case tabArtists:
		return m.view.artists.key(key)
	case tabAlbums, tabPlaylists:
		return m.gridKey(key)
	case tabRadio:
		return m.radioKey(key)
	case tabSources:
		return m.view.sources.key(key)
	case tabTracks, tabQueue:
		return nil, false
	default:
		return nil, false
	}
}

// gridKey hands a key press of the Albums tab or the Playlists view to its grid: the view toggle
// key, and while the grid shows, the keys that move between its cards. The detail, while it
// shows, takes the keys instead.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command that loads the rows the grid shows, or nil.
//   - bool: whether the grid took the key.
func (m *Model) gridKey(key string) (tea.Cmd, bool) {
	sh := m.view.openShelf()
	if sh.detail != nil {
		return nil, false
	}

	cmd, ok := sh.grid.key(key, sh.albums, &sh.albumList)
	if ok {
		sh.follow(listRows(m.height))
	}

	return cmd, ok
}

// viewMsg handles the messages of the views other than the Search view: the artists, albums
// and tracks the Artists view asked for, the pages of the Tracks view, the stations the Radio
// view asked for, the tracks and the way back of the album detail, the outcomes of the Sources
// view's calls, the changes they make to the source list, and the terminal's color depth and
// the covers the art tiles asked for.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was a view's to handle.
func (m *Model) viewMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.view.sources.update(msg); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case radioStationsMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not list the radio stations")
		}

		m.view.radio.land(&msg)

		return nil, true
	case albumTracksMsg:
		m.landDetail(&msg)

		return nil, true
	case albumBackMsg:
		m.view.openShelf().detail = nil

		return nil, true
	case sourcesChangedMsg:
		return m.sourcesChanged(msg), true
	case addSourceMsg:
		return m.openAddMenu(), true
	case signInMsg:
		return m.withSecrets(serverFlow{key: msg.key, kind: flowSignIn}), true
	default:
		return m.otherViewMsg(msg)
	}
}

// otherViewMsg handles the messages of the Artists, Tracks, Now playing and Settings views, of the
// Radio view's Browse and of the art tiles, which viewMsg leaves: the artists, albums and tracks
// the Artists view asked for, what the Settings view read and wrote and what its sections ask for,
// the pages of the Tracks view, Browse's messages and the keys its search field takes, the
// scrobbler's reports, which the Now playing view shows, the outcome of keeping a theme, whose
// failure is logged, and the terminal's color depth and the covers the art tiles asked for. They
// arrive whether the views show or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Artists, Tracks, Now playing or Settings view's,
//     Browse's, or the art tiles'.
func (m *Model) otherViewMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.view.artists.update(msg); ok {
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
	case trackPageMsg:
		return m.view.tracks.land(&msg), true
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
func (m *Model) sourcesChanged(msg sourcesChangedMsg) tea.Cmd {
	m.view.search.setMembers(m.lineup.participants())

	if !msg.switched {
		return nil
	}

	m.view.shelf.detail = nil
	m.showSource()

	return tea.Batch(m.loadAlbums(), m.reopenTab())
}

// reopenTab lists the active source again in the open Artists or Tracks view, after a source
// switch or a refresh started a new generation. Their listings follow the generation, so the
// view starts over from the top. The other views list no source of their own.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the open view, or nil.
func (m *Model) reopenTab() tea.Cmd {
	switch m.view.tab {
	case tabArtists:
		return m.view.artists.open()
	case tabTracks:
		return m.view.tracks.open()
	case tabAlbums, tabPlaylists, tabQueue, tabRadio, tabSources:
		return nil
	default:
		return nil
	}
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
		if m.view.shelf.detail != nil {
			return m.detailKey(key)
		}

		return m.albumKey(key)
	case tabPlaylists:
		if m.view.lists.shelf.detail != nil {
			cmd, _ := m.view.lists.shelf.detail.key(key)

			return cmd
		}

		return m.playlistKey(key)
	case tabTracks:
		cmd, _ := m.view.tracks.key(key)

		return cmd
	case tabQueue:
		cmd, _ := m.view.queue.key(key, &m.state)

		return cmd
	case tabArtists, tabRadio, tabSources:
		return nil
	default:
		return nil
	}
}
