// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
)

// toastRemoveTitle reports a station that could not be removed.
const toastRemoveTitle = "Could not remove station"

// landImport takes in the outcome of the Import dialog's import: the stations it added show in
// the Radio view, and a toast counts them. A failure is logged, and the dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that list the stations and time the toast, or nil.
func (m *Model) landImport(msg *stationimport.ImportedMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not import the stations")
	}

	if msg.Tally.Added == 0 {
		return nil
	}

	return tea.Batch(
		m.view.radio.Load(),
		m.view.toasts.Push(toast.Info, toastImportedTitle, format.Plural(msg.Tally.Added, "station")+importedCopy),
	)
}

// landStation takes in the outcome of adding a station. An added station shows in the Radio
// view, which lists the stations again. A failed add is logged, and its dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command that lists the stations again, or nil.
func (m *Model) landStation(msg *stationdialog.AddedMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not add the station")

		return nil
	}

	return m.view.radio.Load()
}

// openAddStation opens the Add station dialog, which adds the station through adder: the first
// run's setup or the Radio view's editor.
//
// Parameters:
//   - adder: adds the station.
func (m *Model) openAddStation(adder stationdialog.Adder) {
	m.openDialog(stationdialog.New(stationdialog.Deps{Adder: adder, Editor: nil, Remover: nil, Run: m.run}))
}

// openEditStation opens the Edit station dialog of a station the Radio view lists.
//
// Parameters:
//   - listed: the station.
func (m *Model) openEditStation(listed *radio.Station) {
	station := editedStation(listed)

	m.openDialog(stationdialog.NewEdit(m.stationDeps(), &station))
}

// openStationImport opens the Import M3U/PLS dialog, which knows the stations the Radio view
// lists by name and stream URL.
//
// Parameters:
//   - listed: the stations the Radio view lists.
func (m *Model) openStationImport(listed []radio.Station) {
	known := make([]stations.Entry, 0, len(listed))
	for i := range listed {
		known = append(known, stations.Entry{Name: listed[i].Name, URL: listed[i].URL})
	}

	m.openDialog(stationimport.New(stationimport.Deps{Importer: m.opts.Radio.Stations, Run: m.run}, known))
}

// stationDeps returns what the Radio view's station dialogs call: the model's station editor,
// which adds, saves and removes the stations, and how the model runs their calls.
//
// Returns:
//   - stationdialog.Deps: the dependencies.
func (m *Model) stationDeps() stationdialog.Deps {
	editor := m.opts.Radio.Stations

	return stationdialog.Deps{Adder: editor, Editor: editor, Remover: editor, Run: m.run}
}

// stationOutcome takes in the outcomes of the station dialogs that change the stations whether
// the dialog still shows or not: an add, a save, a removal and an import, which list the
// stations again, and the Edit station dialog's ask to remove its station, which opens the
// dialog that confirms it. A removal that failed is logged and toasted.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) stationOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case stationdialog.AddedMsg:
		return m.landStation(&msg), true
	case stationdialog.SavedMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Msg("could not save the station")

			return nil, true
		}

		return m.view.radio.Load(), true
	case stationdialog.RemoveAskMsg:
		if m.opts.Radio.Stations != nil {
			m.openDialog(stationdialog.NewRemove(m.stationDeps(), &msg.Station))
		}

		return nil, true
	case stationdialog.RemovedMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Msg("could not remove the station")

			return tea.Batch(m.view.toasts.Fail(msg.Err, toastRemoveTitle), m.view.radio.Load()), true
		}

		return m.view.radio.Load(), true
	case stationimport.ImportedMsg:
		return m.landImport(&msg), true
	default:
		return nil, false
	}
}

// editedStation returns a station the Radio view lists as the station dialogs edit it.
//
// Parameters:
//   - listed: the station.
//
// Returns:
//   - stationdialog.Station: its name, stream URL, genre and country.
func editedStation(listed *radio.Station) stationdialog.Station {
	return stationdialog.Station{Name: listed.Name, URL: listed.URL, Genre: listed.Genre, Country: listed.Country}
}
