// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Importer reads the playlists the Import dialog names and adds the stations it checks. Its
// calls run outside the update loop.
type Importer interface {
	// ReadPlaylist reads the stations of the M3U or PLS playlist at path, which may start with ~.
	ReadPlaylist(ctx context.Context, path string) ([]stations.Entry, error)
	// ImportStations adds the stations of a playlist, leaving out each whose name a station has.
	ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error)
}

// importDeps is what the dialog calls outside itself.
type importDeps struct {
	// Importer reads the playlist and adds the stations.
	Importer Importer
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// importDialog is the Import M3U/PLS dialog, which "i" opens in the Radio view.
//
// It shows the playlist's path, then the stations in the playlist, each with a check box. Cancel
// and Import follow. The stations the Radio view lists already are marked and left unchecked.
//
// An importDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcomes back as messages for land.
type importDialog struct {
	// deps reads the playlist and adds the stations.
	deps importDeps
	// known holds the names and stream URLs of the stations added already.
	known map[string]bool
	// status is the status line.
	status form.Status
	// entries are the playlist's stations, in its order, once it has been read.
	entries []row
	// path is the playlist's path.
	path form.Input
	// pos is the cursor on the stations and the first one shown.
	pos paging.Position
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of a call older than the last one is dropped.
	gen uint64
	// busy reports whether a read or an import is in flight.
	busy bool
}

// row is one station of the playlist the Import dialog read.
type row struct {
	// entry is the station's name and stream URL.
	entry stations.Entry
	// checked reports whether Import adds the station.
	checked bool
	// added reports whether the Radio view lists the station already.
	added bool
}

// Controls of the Import dialog, in focus order. The clicks on the stations count from
// Controls up.
const (
	// fileControl is the File field.
	fileControl = iota
	// listControl is the list of stations.
	listControl
	// cancelControl is the Cancel button.
	cancelControl
	// importControl is the Import button.
	importControl
	// controls is how many controls take focus.
	controls
)

// Keys and copy of the Import dialog, from the Import M3U/PLS board.
const (
	// title is the dialog's title.
	title = "Import M3U/PLS"
	// importCopy is the button that adds the checked stations.
	importCopy = "Import"
	// alreadyAddedCopy follows the count of the stations the Radio view lists already.
	alreadyAddedCopy = " already added"
	// readingCopy is the status line while the playlist is read.
	readingCopy = "Reading…"
	// importingCopy is the status line while the stations are added.
	importingCopy = "Importing…"
	// fileMissingCopy is the status line of a path where no file exists.
	fileMissingCopy = "File not found"
	// noneCheckedCopy is the status line of an import with no station checked.
	noneCheckedCopy = "Check a station to import"
)

// The Import dialog is an open dialog that lists its blank rows and moves through its stations
// with the wheel.
var (
	_ dialog.Dialog   = (*importDialog)(nil)
	_ box.GapLister   = (*importDialog)(nil)
	_ dialog.Scroller = (*importDialog)(nil)
)

// newDialog returns the Import dialog with an empty path in focus.
//
// Parameters:
//   - deps: the importer that reads the playlist and adds the stations, and how its calls run.
//   - listed: the stations the Radio view lists, by name and stream URL.
//
// Returns:
//   - *importDialog: the dialog.
func newDialog(deps importDeps, listed []stations.Entry) *importDialog {
	known := make(map[string]bool, len(listed)+len(listed))
	for _, each := range listed {
		known[each.Name], known[each.URL] = true, true
	}

	return &importDialog{
		deps: deps, known: known, status: form.Status{Text: "", Tone: form.ToneNone},
		path: form.NewInput(""), entries: nil, pos: paging.Position{Cursor: 0, Offset: 0, Free: false},
		focus: form.Focus{At: fileControl, Count: controls}, gen: 0, busy: false,
	}
}

// Land takes in the outcome of the dialog's read or import. A read that found stations lists
// them with the focus on them. It checks every one the Radio view does not list yet. An import
// that succeeded closes the dialog.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, since the dialog starts nothing as a call ends.
//   - bool: whether the dialog closed.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *importDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case readMsg:
		d.busy = false

		if msg.err != nil {
			d.status = importStatus(msg.err)

			return nil, false, true
		}

		d.read(msg.entries)

		return nil, false, true
	case importedMsg:
		d.busy = false

		if msg.Err == nil {
			return nil, true, true
		}

		d.status = status.Failed(msg.Err)

		return nil, false, true
	default:
		return nil, false, mine
	}
}

// Release drops nothing, since the dialog has no secret.
func (d *importDialog) Release() {}
