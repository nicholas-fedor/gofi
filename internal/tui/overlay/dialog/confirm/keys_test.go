// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Copy of the dialog the tests ask with.
const (
	// removeCopy is the dialog's action.
	removeCopy = "Remove"
	// noScanCopy is the dialog's first line.
	noScanCopy = "gofi stops scanning this folder."
	// leaveCopy is the dialog's second line.
	leaveCopy = "Its tracks leave the library."
)

// confirmed returns a confirm dialog that counts how often its action was taken.
//
// Parameters:
//   - taken: the count to add to.
//
// Returns:
//   - *Dialog: the dialog.
func confirmed(taken *int) *Dialog {
	return New("Remove ~/Music", removeCopy, []Line{
		{Text: noScanCopy, Tone: theme.TextMuted}, {Text: leaveCopy, Tone: theme.TextDim},
	}, func() tea.Cmd {
		*taken++

		return nil
	})
}

// TestDialogKey covers the confirm dialog's keys:
//   - y takes the action.
//   - n and esc close it.
//   - enter presses the button in focus, which opens on the action.
//   - tab and the arrows move the focus.
//
// A paste does nothing.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	// tests lists key presses with whether the dialog closed after the last and how often the
	// action was taken.
	tests := []struct {
		name   string
		keys   []string
		closed bool
		taken  int
	}{
		{"y", []string{"y"}, true, 1},
		{"n", []string{"n"}, true, 0},
		{"esc", []string{"esc"}, true, 0},
		{"enter on the action", []string{"enter"}, true, 1},
		{"enter on Cancel", []string{"left", "enter"}, true, 0},
		{"tab and back", []string{"tab", "shift+tab", "enter"}, true, 1},
		{"other keys wait", []string{"x"}, false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			taken := 0
			ask := confirmed(&taken)

			var closed bool

			for _, key := range tt.keys {
				_, closed = ask.Key(key, "")
			}

			assert.Equal(t, tt.closed, closed)
			assert.Equal(t, tt.taken, taken)
			assert.Nil(t, ask.Paste("text"))
		})
	}
}
