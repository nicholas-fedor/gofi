// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
)

// StationEditor adds, changes and removes the radio stations the Radio view lists, and reads the
// playlists its Import dialog names. Its calls run outside the update loop.
type StationEditor interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (stations.Station, error)
	// UpdateStation changes the name, the stream URL, the genre and the country of the station
	// with name.
	UpdateStation(ctx context.Context, name string, change stations.Change) (stations.Station, error)
	// RemoveStation removes the station with name.
	RemoveStation(ctx context.Context, name string) error
	// ReadPlaylist reads the stations of the M3U or PLS playlist at path, which may start with ~.
	ReadPlaylist(ctx context.Context, path string) ([]stations.Entry, error)
	// ImportStations adds the stations of a playlist, leaving out each whose name a station has.
	ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error)
	// Find returns the station the user keeps with an ID, as a play or a favorite names it.
	Find(ctx context.Context, ref string) (stations.Station, error)
	// Keep returns the station the user added with a stream address, adding it first when the
	// stations do not hold it.
	Keep(ctx context.Context, entry *stations.Entry, details stations.Details) (stations.Station, error)
}

// Toast copy of the station dialogs. No board shows it.
const (
	// toastRemoveTitle reports a station that could not be removed.
	toastRemoveTitle = "Could not remove station"
	// toastImportedTitle reports the stations the Import dialog added.
	toastImportedTitle = "Stations imported"
	// importedCopy follows the count of the stations the Import dialog added.
	importedCopy = " added"
)

// The stations library keeps the stations the Radio view changes. The first run's setup adds the
// stations of the Add station dialog, and the editor those of Browse and of the station dialogs.
var (
	_ StationEditor          = (*stations.Library)(nil)
	_ stationdialog.Adder    = StationEditor(nil)
	_ stationdialog.Editor   = StationEditor(nil)
	_ stationdialog.Remover  = StationEditor(nil)
	_ stationimport.Importer = StationEditor(nil)
	_ radio.Adder            = StationEditor(nil)
)

// stationAsk opens the station dialog the Radio view asks for: the Add station dialog, the Edit
// station dialog of a station, or the Import M3U/PLS dialog. A TUI without a station editor opens
// none of them.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, as opening starts no command.
//   - bool: whether the message was such an ask.
func (m *Model) stationAsk(msg tea.Msg) (tea.Cmd, bool) {
	editor := m.opts.Radio.Stations

	switch msg := msg.(type) {
	case radio.AddStationAskMsg:
		if editor != nil {
			m.openAddStation(editor)
		}
	case radio.EditStationAskMsg:
		if editor != nil {
			m.openEditStation(&msg.Station)
		}
	case radio.ImportAskMsg:
		if editor != nil {
			m.openStationImport(msg.Stations)
		}
	default:
		return nil, false
	}

	return nil, true
}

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
		m.libraryChanged(changes.KindStations),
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

	return m.libraryChanged(changes.KindStations)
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

// stationOutcome takes in the outcomes of the station dialogs that change the stations, whether the
// dialog still shows or not. An add, a save, a removal and an import list the stations again. The
// Edit station dialog's ask to remove its station opens the dialog that confirms it. A removal that
// failed is logged and toasted.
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

		return m.libraryChanged(changes.KindStations), true
	case stationdialog.RemoveAskMsg:
		if m.opts.Radio.Stations != nil {
			m.openDialog(stationdialog.NewRemove(m.stationDeps(), &msg.Station))
		}

		return nil, true
	case stationdialog.RemovedMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Msg("could not remove the station")

			failed := m.view.toasts.Fail(msg.Err, toastRemoveTitle)

			return tea.Batch(failed, m.libraryChanged(changes.KindStations)), true
		}

		return m.libraryChanged(changes.KindStations), true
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
