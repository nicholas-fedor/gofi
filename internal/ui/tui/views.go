// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// runFunc turns work into a command that runs outside the update loop, under the context the
// model was made with, as [Model]'s run does.
type runFunc func(fn func(ctx context.Context) tea.Msg) tea.Cmd

// callFunc turns a controller call into a command that runs outside the update loop and
// reports its failure as an errMsg, as [Model.call] does.
type callFunc func(fn func(ctx context.Context) error) tea.Cmd

// openTab opens a view of the compact and full layouts, and closes the album detail, so the
// Albums key goes back to the album list. A view that changes readies its state: the Queue view
// puts its cursor on the playing entry, the Radio view loads its stations the first time it
// opens, and the Sources view reads the details its cards show.
//
// Parameters:
//   - next: the view to open.
//
// Returns:
//   - tea.Cmd: the command the view starts as it opens, or nil.
func (m *Model) openTab(next tab) tea.Cmd {
	if next == m.view.tab {
		m.view.detail = nil

		return nil
	}

	m.view.tab = next
	m.view.detail = nil

	switch next {
	case tabQueue:
		m.view.queue.open(&m.state)
	case tabRadio:
		if !m.view.radio.loaded {
			return m.view.radio.load()
		}
	case tabSources:
		return m.view.sources.open()
	case tabArtists, tabAlbums, tabTracks:
		// These views keep their state while they are closed.
	default:
		// No other views exist.
	}

	return nil
}

// helpMsg handles the key presses of the help overlay: every key but ctrl+c while it shows, and
// the help key that opens it. The help key opens it over the compact and full layouts, unless
// the source menu or the remove dialog of the Sources view is open, or the search input has
// focus, where the key types a question mark.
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
//   - bool: whether the layout browses and neither the source menu, the remove dialog nor the
//     search input takes the key.
func (m *Model) helpAllowed() bool {
	vw := &m.view

	return browses(modeFor(m.width, m.height)) && !vw.menu.open && vw.sources.removing == "" &&
		(!vw.searching || !vw.typing)
}

// press handles a key press outside the Search view. The open view of the compact and full
// layouts takes it first when it binds keys the global keys also use, and the rest go to key.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) press(key string) tea.Cmd {
	if cmd, ok := m.viewKey(key); ok {
		return cmd
	}

	return m.key(key)
}

// viewKey hands a key press to the open view before the global keys, for the views that bind
// keys they also use: n adds a source on the Sources view, whose remove dialog takes every key
// but ctrl+c, and the Radio view keeps n from skipping the track and ctrl+r from refreshing the
// active source. The source menu, when open, and the mini layout take the key instead.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key.
func (m *Model) viewKey(key string) (tea.Cmd, bool) {
	if m.view.menu.open || !browses(modeFor(m.width, m.height)) {
		return nil, false
	}

	switch m.view.tab {
	case tabRadio:
		return m.view.radio.key(key)
	case tabSources:
		return m.view.sources.key(key)
	case tabArtists, tabAlbums, tabTracks, tabQueue:
		return nil, false
	default:
		return nil, false
	}
}

// viewMsg handles the messages of the views other than the Search view: the stations the
// Radio view asked for, the tracks and the way back of the album detail, the outcomes of the
// Sources view's calls, and the changes they make to the source list.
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
		m.view.detail = nil

		return nil, true
	case sourcesChangedMsg:
		return m.sourcesChanged(msg), true
	case addSourceMsg:
		m.log.Info().Msg("the TUI has no add source flow")

		return nil, true
	case signInMsg:
		m.log.Info().Str("source", msg.key).Msg("the TUI has no sign-in flow")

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

	m.view.detail = nil
	m.showSource()

	return m.loadAlbums()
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
			return m.detailKey(key)
		}

		return m.albumKey(key)
	case tabQueue:
		cmd, _ := m.view.queue.key(key, &m.state)

		return cmd
	case tabArtists, tabTracks, tabRadio, tabSources:
		return nil
	default:
		return nil
	}
}
