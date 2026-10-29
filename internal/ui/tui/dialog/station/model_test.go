// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestNew covers the station dialogs as they open, both with the focus on the name and no status
// line:
//   - Add station, with empty fields, two buttons and the zero station.
//   - Edit station, with the station's fields, three buttons and the station it edits.
func TestNew(t *testing.T) {
	t.Parallel()

	add := New(deps(t, designtest.NewStations()))
	assert.Equal(t, addStationCopy, add.Title())
	assert.Empty(t, add.Name())
	assert.Equal(t, Station{Name: "", URL: "", Genre: "", Country: ""}, add.Station())
	assert.Equal(t, Fields+2, add.focus.Count)
	assert.Equal(t, NameControl, add.Focus())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, add.Status())

	station := ntsRadio()
	edit := NewEdit(deps(t, designtest.NewStations()), &station)
	assert.Equal(t, editStationCopy, edit.Title())
	assert.Equal(t, "NTS Radio 1", edit.Name())
	assert.Equal(t, station, edit.Station())
	assert.Equal(t, Fields+3, edit.focus.Count)

	_, _, ok := edit.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	edit.Release()
}
