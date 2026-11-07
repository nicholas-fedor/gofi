// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// Toast copy of an import. No board shows it.
const (
	// importedTitle reports the stations the dialog added.
	importedTitle = "Stations imported"
	// importedCopy follows the count of the stations the dialog added.
	importedCopy = " added"
)

// Spec returns the spec of the Import M3U/PLS dialog a view asks for, which opens nothing while gofi
// keeps no stations here, and of its outcome, whether the dialog still shows or not. The stations
// an import added tell the views the stations changed, and a toast counts them. A failure is
// logged, and the dialog says why.
//
// Parameters:
//   - importer: reads the playlists and adds their stations, or nil while gofi keeps none here.
//
// Returns:
//   - panel.DialogSpec: the spec.
func Spec(importer Importer) panel.DialogSpec {
	return panel.DialogSpec{
		Open: func(rt *panel.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			asked, ok := msg.(panel.ImportStationsMsg)
			switch {
			case !ok:
				return nil, nil, false
			case importer == nil:
				return nil, nil, true
			default:
				return New(Deps{Importer: importer, Run: rt.Run}, asked.Known), nil, true
			}
		},
		Land: func(_ *panel.Runtime, msg tea.Msg) (tea.Cmd, bool) {
			done, ok := msg.(ImportedMsg)
			if !ok {
				return nil, false
			}

			return imported(&done), true
		},
	}
}

// imported takes in the outcome of an import, as [Spec] describes.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the asks the outcome makes of the TUI, or nil.
func imported(msg *ImportedMsg) tea.Cmd {
	var logged tea.Cmd

	if msg.Err != nil {
		logged = panel.Ask(panel.LogMsg{Err: msg.Err, Msg: "could not import the stations"})
	}

	if msg.Tally.Added == 0 {
		return logged
	}

	body := format.Plural(msg.Tally.Added, "station") + importedCopy
	counted := panel.ToastMsg{Err: nil, Title: importedTitle, Body: body, Kind: toast.Info}

	return tea.Batch(logged, panel.Ask(panel.ChangedMsg{Kind: changes.KindStations}), panel.Ask(counted))
}
