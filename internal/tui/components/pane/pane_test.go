// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pane

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestPaneStops covers the lines the cursor stops on, and the act under a cursor that stops on
// no line.
func TestPaneStops(t *testing.T) {
	t.Parallel()

	lines := []Line{blankLine(), {Act: PressAct(nil), Label: "a", Cells: nil, Value: NoValue(), kind: lineRow}}

	assert.Equal(t, []int{1}, Stops(lines))

	_, ok := CursorAct(lines, Stops(lines), 1)
	assert.False(t, ok)

	_, ok = CursorAct(lines, Stops(lines), -1)
	assert.False(t, ok)

	act, ok := CursorAct(lines, Stops(lines), 0)
	require.True(t, ok)
	assert.Equal(t, ActPress, act.Kind)
}

// TestActChosen covers the pill a choice shows chosen, which is the one with the setting's value,
// or the first when the setting's value is none of them.
func TestActChosen(t *testing.T) {
	t.Parallel()

	values := settings.DefaultValues()
	act := ChoiceAct(settings.ReplayGainKey, "off", "track", "album", "auto")

	held := values[settings.ReplayGainKey]
	held.Text = "album"
	values[settings.ReplayGainKey] = held
	assert.Equal(t, 2, act.Chosen(values))

	held.Text = "loud"
	values[settings.ReplayGainKey] = held
	assert.Equal(t, 0, act.Chosen(values))
}
