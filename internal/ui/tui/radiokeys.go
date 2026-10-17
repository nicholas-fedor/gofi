// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Toast copy of the Radio view. No board shows it.
const (
	// toastStationAddedTitle reports a station Browse added to the stations.
	toastStationAddedTitle = "Added to stations"
	// toastStationKnownTitle reports a station Browse found that the stations hold already.
	toastStationKnownTitle = "Already in stations"
	// toastStationAddTitle reports a station Browse could not add.
	toastStationAddTitle = "Could not add station"
	// toastImportedTitle reports the stations the Import dialog added.
	toastImportedTitle = "Stations imported"
	// importedCopy follows the count of the stations the Import dialog added.
	importedCopy = " added"
)

// radioKey handles a key press of the Radio view before the global keys. While Browse shows, it
// takes Browse's keys, and esc goes back to the list. On the list, n opens the Add station
// dialog, e the Edit station dialog of the station under the cursor, i the Import M3U/PLS dialog
// and b Browse, and the list keys go to the list.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view handled the key. Other keys, such as the playback keys, are left
//     to the caller.
func (m *Model) radioKey(key string) (tea.Cmd, bool) {
	radio := m.view.radio

	switch {
	case radio.browsing():
		return m.browseKey(key)
	case m.radioDialog(key):
		return nil, true
	case key == radioBrowseKey:
		return radio.openBrowse(), true
	default:
		return radio.key(key)
	}
}

// browseKey handles a key press while Browse shows: esc goes back to the list, the favorite key
// marks or unmarks the station under the cursor, adding it to the stations first, and Browse
// takes its own keys. The main panel takes the focus as the search field does.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether Browse handled the key.
func (m *Model) browseKey(key string) (tea.Cmd, bool) {
	radio := m.view.radio

	switch key {
	case keymap.Esc:
		radio.closeBrowse()

		return nil, true
	case keymap.Favorite:
		return m.favoriteFound(), true
	default:
	}

	cmd, ok := radio.browse.key(key)
	if radio.browse.typing {
		m.view.focus = focusMain
	}

	return cmd, ok
}

// radioDialog opens the dialog a key of the Radio list stands for: n the Add station dialog, e
// the Edit station dialog of the station under the cursor, and i the Import M3U/PLS dialog. A
// model without a station editor opens none of them.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key stands for a dialog, which it takes even when no dialog opens, so n
//     does not skip the track while the Radio view shows.
func (m *Model) radioDialog(key string) bool {
	editor, radio := m.opts.Radio.Stations, m.view.radio

	switch key {
	case radioNewKey:
		if editor != nil {
			m.openDialog(newStationDialog(editor, m.run))
		}
	case radioEditKey:
		if editor != nil && radio.pos.Cursor < len(radio.stations) {
			m.openDialog(newEditStationDialog(editor, m.run, &radio.stations[radio.pos.Cursor]))
		}
	case radioImportKey:
		if editor != nil {
			m.openDialog(newImportDialog(editor, m.run, radio.stations))
		}
	default:
		return false
	}

	return true
}

// radioMsg handles the messages of the Radio view's Browse whether it shows or not: its pages,
// pauses and lists, and the outcome of its adds. While its search field has focus in a layout
// that shows it, with nothing over it, it takes every key press but ctrl+c.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was Browse's.
func (m *Model) radioMsg(msg tea.Msg) (tea.Cmd, bool) {
	radio := m.view.radio

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if !m.radioTyping() || msg.String() == keymap.Quit {
			return nil, false
		}

		return radio.browse.typeKey(msg.String(), msg.Text), true
	case browseAddedMsg:
		return m.landBrowseAdd(&msg), true
	case browsePageMsg, browseTickMsg, browseListMsg:
		if radio.browse == nil {
			return nil, true
		}

		return radio.browse.update(msg)
	default:
		return nil, false
	}
}

// radioPaste puts pasted text into Browse's search field while it takes the keys.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the timer of the pause, or nil.
func (m *Model) radioPaste(text string) tea.Cmd {
	if !m.radioTyping() {
		return nil
	}

	return m.view.radio.browse.paste(form.OneLine(text))
}

// radioTyping reports whether Browse's search field takes the keys: Browse shows in the Radio
// view of a layout that draws it, with no view over it, and its field has focus.
//
// Returns:
//   - bool: whether the field takes the keys.
func (m *Model) radioTyping() bool {
	return m.view.tab == tabRadio && m.view.radio.typing() && layout.Browses(layout.For(m.width, m.height)) &&
		!tabHidden(&m.view)
}

// radioCrumbs returns what the breadcrumb shows after the open view's name for Browse: its title
// while it shows in the Radio view.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - []string: Browse's title, or nil.
func radioCrumbs(vw *view) []string {
	if vw.tab != tabRadio || !vw.radio.browsing() {
		return nil
	}

	return []string{browseTitle}
}

// radioOutcome takes in the outcomes of the Radio view's dialogs that change the stations
// whether the dialog still shows or not: a save, a removal and an import, which list the
// stations again, and the Edit station dialog's ask to remove its station, which opens the
// dialog that confirms it. A removal that failed is logged and toasted.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) radioOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case stationSavedMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not save the station")

			return nil, true
		}

		return m.view.radio.load(), true
	case stationRemoveAskMsg:
		if m.opts.Radio.Stations != nil {
			m.openDialog(newStationRemoveDialog(m.opts.Radio.Stations, m.run, &msg.station))
		}

		return nil, true
	case stationRemovedMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not remove the station")

			return tea.Batch(m.view.toasts.Fail(msg.err, toastRemoveTitle), m.view.radio.load()), true
		}

		return m.view.radio.load(), true
	case stationsImportedMsg:
		return m.landImport(&msg), true
	default:
		return nil, false
	}
}

// landImport takes in the outcome of the Import dialog's import: the stations it added show in
// the Radio view, and a toast counts them. A failure is logged, and the dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that list the stations and time the toast, or nil.
func (m *Model) landImport(msg *stationsImportedMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not import the stations")
	}

	if msg.tally.Added == 0 {
		return nil
	}

	return tea.Batch(
		m.view.radio.load(),
		m.view.toasts.Push(toast.Info, toastImportedTitle, format.Plural(msg.tally.Added, "station")+importedCopy),
	)
}

// landBrowseAdd takes in the outcome of adding a station Browse found: the station shows in the
// Radio view, and a toast names it. A station the stations hold already says so, and another
// failure is logged and toasted.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that list the stations and time the toast.
func (m *Model) landBrowseAdd(msg *browseAddedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.err, stations.ErrExists):
		return m.view.toasts.Push(toast.Info, toastStationKnownTitle, msg.name)
	case msg.err != nil:
		m.log.Warn().Err(msg.err).Msg("could not add the station")

		return m.view.toasts.Fail(msg.err, toastStationAddTitle)
	default:
		return tea.Batch(m.view.radio.load(), m.view.toasts.Push(toast.Info, toastStationAddedTitle, msg.name))
	}
}

// browsing reports whether Browse shows in place of the Radio list. A nil view, as the design
// tests of other views leave it, shows no Browse.
//
// Returns:
//   - bool: whether Browse shows.
func (s *radioState) browsing() bool {
	return s != nil && s.browseOpen && s.browse != nil
}

// typing reports whether Browse shows with the focus in its search field.
//
// Returns:
//   - bool: whether the field takes the keys.
func (s *radioState) typing() bool {
	return s.browsing() && s.browse.typing
}

// picking reports whether a picker's menu of Browse is open.
//
// Returns:
//   - bool: whether the menu shows.
func (s *radioState) picking() bool {
	return s.browsing() && s.browse.picker.open
}

// closePicker closes Browse's open picker menu, if any.
func (s *radioState) closePicker() {
	if s.picking() {
		s.browse.picker.open = false
	}
}

// openBrowse shows Browse in place of the list. Its first query starts the first time it opens,
// and it keeps its search and its stations when it opens again. A model without a directory
// offers no Browse.
//
// Returns:
//   - tea.Cmd: the commands for the first stations, or nil.
func (s *radioState) openBrowse() tea.Cmd {
	if s.finder.dir == nil {
		return nil
	}

	if s.browse == nil {
		s.browse = newBrowseState(&s.finder, s.player, s.run)
	}

	s.browseOpen = true

	return tea.Batch(s.browse.resize(s.rows-browseHead), s.browse.start())
}

// closeBrowse goes back to the list, closing Browse's picker menu and its search field.
func (s *radioState) closeBrowse() {
	s.browseOpen = false

	if s.browse != nil {
		s.browse.picker.open, s.browse.typing = false, false
	}
}
