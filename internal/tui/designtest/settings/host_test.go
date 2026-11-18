// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
)

// TestHost covers the fake host.
//
// It holds the board's settings and the value a write parses to. It records every write, and
// hands out the menu and the field a test sets.
func TestHost(t *testing.T) {
	t.Parallel()

	host := NewHost()
	assert.Equal(t, "album", host.Values().Text(settings.ReplayGainKey), "the board's settings")

	assert.Nil(t, host.Write(settings.ReplayGainKey, "track"))
	assert.Nil(t, host.Write(settings.ReplayGainKey, "loud"))
	assert.Equal(t, "track", host.Values().Text(settings.ReplayGainKey), "a refused value changes nothing")
	assert.Equal(t, []string{settings.ReplayGainKey + "=track", settings.ReplayGainKey + "=loud"}, host.Writes())

	assert.Nil(t, host.MenuOf(settings.TerminalKey))

	host.Menu = &pane.PickerMenu{Edit: nil, Key: settings.TerminalKey, Rows: nil, Width: 0, Cursor: 0, Chosen: 0, Ruled: false}
	assert.Same(t, host.Menu, host.MenuOf(settings.TerminalKey))
	assert.Nil(t, host.MenuOf(settings.SampleRateKey), "another picker's menu")

	assert.False(t, host.Editing(settings.TerminalKey))
	assert.Nil(t, host.FieldValue(settings.TerminalKey).Input)

	host.EditWith(settings.TerminalKey, "foot")
	require.True(t, host.Editing(settings.TerminalKey))

	field := host.FieldValue(settings.TerminalKey)
	require.NotNil(t, field.Input)
	assert.Equal(t, "foot", field.Input.Text())
	assert.Equal(t, pane.ValueField, field.Kind)
}

// TestLabels covers the labels of the lines the cursor stops on, which skip the lines it does not.
func TestLabels(t *testing.T) {
	t.Parallel()

	rows := pane.NewRows("Title", "", nil)
	rows.Add("Skipped", "", pane.NoValue(), nil)
	rows.Add("Stop", "", pane.NoValue(), pane.PressAct(nil))

	assert.Equal(t, []string{"Stop"}, Labels(rows.Lines()))
}
