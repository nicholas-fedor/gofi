// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// browseRowZone is a station row of the Radio view's Browse.
type browseRowZone struct {
	// index is the station's place in the listing.
	index int
}

// browseSearchZone is the search field of Browse.
type browseSearchZone struct{}

// browsePickerZone is a filter picker of Browse, or its sort picker.
type browsePickerZone struct {
	// kind is the picker.
	kind pickKind
}

// browseBackZone is the back hint of Browse, which goes back to the Radio list.
type browseBackZone struct{}

// Browse's rows take clicks, double-clicks and the wheel, and its field, pickers and back hint
// take clicks.
var (
	_ clicker  = browseRowZone{index: 0}
	_ opener   = browseRowZone{index: 0}
	_ scroller = browseRowZone{index: 0}
	_ clicker  = browseSearchZone{}
	_ clicker  = browsePickerZone{kind: pickTag}
	_ clicker  = browseBackZone{}
)

// click selects the station.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list may now show, or nil.
func (z browseRowZone) click(model *Model) tea.Cmd {
	if !model.view.radio.browsing() {
		return nil
	}

	browse := model.view.radio.browse

	browse.typing = false

	return browse.point(z.index)
}

// open plays the station, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the play, or nil.
func (z browseRowZone) open(model *Model) tea.Cmd {
	cmd := z.click(model)
	if !model.view.radio.browsing() {
		return cmd
	}

	return tea.Batch(cmd, model.view.radio.browse.play())
}

// scroll moves the cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list may now show, or nil.
func (browseRowZone) scroll(model *Model, key string) tea.Cmd {
	if !model.view.radio.browsing() {
		return nil
	}

	return model.view.radio.browse.move(key)
}

// click puts the focus in the search field, as / does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (browseSearchZone) click(model *Model) tea.Cmd {
	cmd, _ := model.radioKey(browseSearchKey)

	return cmd
}

// click opens the picker's menu.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the request for the picker's list, or nil.
func (z browsePickerZone) click(model *Model) tea.Cmd {
	if !model.view.radio.browsing() {
		return nil
	}

	return model.view.radio.browse.openPicker(z.kind)
}

// click goes back to the Radio list, as esc does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (browseBackZone) click(model *Model) tea.Cmd {
	cmd, _ := model.radioKey(keymap.Esc)

	return cmd
}
