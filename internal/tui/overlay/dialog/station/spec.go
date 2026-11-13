// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Stations adds, saves and removes the stations the dialogs change.
type Stations interface {
	Adder
	Editor
	Remover
}

// removeFailedTitle reports a station that could not be removed. No board shows it.
const removeFailedTitle = "Could not remove station"

// Spec returns the spec of the station dialogs a view asks for, and of their outcomes, whether the
// dialog still shows or not:
//   - the Add station and Edit station dialogs, and the question before a station is removed, which
//     the Edit station dialog asks for. They open nothing while gofi keeps no stations here.
//   - an add or a save that went through, and a removal either way, which tell the views the
//     stations changed.
//   - a failed add or save, which is logged while the dialog says why, and a failed removal,
//     which is logged and which a toast reports.
//
// Parameters:
//   - kept: the stations, or nil while gofi keeps none here.
//
// Returns:
//   - panel.DialogSpec: the spec.
func Spec(kept Stations) panel.DialogSpec {
	return panel.DialogSpec{
		Open: func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			switch msg.(type) {
			case ask.AddStationMsg, ask.EditStationMsg, RemoveAskMsg:
				if kept == nil {
					return nil, nil, true
				}

				return opened(kept, rt, msg), nil, true
			default:
				return nil, nil, false
			}
		},
		Land: landed,
	}
}

// opened returns the dialog an ask names.
//
// Parameters:
//   - kept: the stations.
//   - rt: runs the dialog's calls.
//   - msg: the ask.
//
// Returns:
//   - dialog.Dialog: the dialog.
//
//nolint:ireturn // A spec opens dialogs of many types, held as dialog.Dialog.
func opened(kept Stations, rt *view.Runtime, msg tea.Msg) dialog.Dialog {
	deps := Deps{Adder: kept, Editor: kept, Remover: kept, Run: rt.Run}

	switch msg := msg.(type) {
	case ask.AddStationMsg:
		return New(Deps{Adder: kept, Editor: nil, Remover: nil, Run: rt.Run})
	case ask.EditStationMsg:
		return NewEdit(deps, &Station{Name: msg.Name, URL: msg.URL, Genre: msg.Genre, Country: msg.Country})
	case RemoveAskMsg:
		return NewRemove(deps, &msg.Station)
	default:
		return nil
	}
}

// landed takes in an outcome of the station dialogs, as [Spec] describes.
//
// Parameters:
//   - _: unused, since the outcomes start no call.
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the asks the outcome makes of the TUI.
//   - bool: whether the message was such an outcome.
func landed(_ *view.Runtime, msg tea.Msg) (tea.Cmd, bool) {
	changed := ask.Ask(ask.ChangedMsg{Kind: changes.KindStations})

	switch msg := msg.(type) {
	case AddedMsg:
		return keptOr(msg.Err, "could not add the station", changed), true
	case SavedMsg:
		return keptOr(msg.Err, "could not save the station", changed), true
	case RemovedMsg:
		if msg.Err == nil {
			return changed, true
		}

		logged := ask.Ask(ask.LogMsg{Err: msg.Err, Msg: "could not remove the station"})

		title, body, ok := ask.Failure(msg.Err, removeFailedTitle)
		if !ok {
			return tea.Batch(logged, changed), true
		}

		failed := ask.ToastMsg{Err: nil, Title: title, Body: body, Kind: ask.Error}

		return tea.Batch(logged, ask.Ask(failed), changed), true
	default:
		return nil, false
	}
}

// keptOr returns the ask that logs a failure, or changed when there was none.
//
// Parameters:
//   - err: the failure, or nil.
//   - what: says what failed.
//   - changed: the ask that tells of the change.
//
// Returns:
//   - tea.Cmd: the ask.
func keptOr(err error, what string, changed tea.Cmd) tea.Cmd {
	if err != nil {
		return ask.Ask(ask.LogMsg{Err: err, Msg: what})
	}

	return changed
}
