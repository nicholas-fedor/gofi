// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// errRefused is the error the mock controller returns to test error handling.
var errRefused = errors.New("refused")

// newTestModel builds a 37x12 model showing the design state, driven by a mock controller with
// no expectations set.
//
// Parameters:
//   - t: the test.
//   - appearance: the appearance setting: auto, dark or light.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func newTestModel(t *testing.T, appearance string) (*Model, *mocks.MockControls) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	ctrl := mocks.NewMockControls(t)
	m := newModel(t.Context(), ctrl, &modelOptions{
		Listed:     nil,
		Themes:     themes,
		Theme:      "gofi",
		Appearance: appearance,
		Log:        zerolog.Nop(),
	})

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})

	st := designtest.State()
	m.Update(live.StateMsg(st))

	return m, ctrl
}

// press sends a key and runs the command it returns, returning the resulting message.
func press(t *testing.T, m *Model, key tea.KeyPressMsg) tea.Msg {
	t.Helper()

	_, cmd := m.Update(key)
	if cmd == nil {
		return nil
	}

	return cmd()
}

// keyRune builds the key press for a printable rune.
func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// tabPress builds the key press that opens a tab.
func tabPress(each panelview.TabNumber) tea.KeyPressMsg {
	return keyRune([]rune(each.Key())[0])
}
