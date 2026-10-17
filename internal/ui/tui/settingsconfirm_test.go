// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// confirmed returns a confirm dialog that counts how often its action was taken.
func confirmed(taken *int) *settingsConfirm {
	return newSettingsConfirm("Remove ~/Music", removeCopy, []confirmLine{
		{text: removeFolderCopy, tone: theme.TextMuted}, {text: droppedTracksCopy, tone: theme.TextDim},
	}, func() tea.Cmd {
		*taken++

		return nil
	})
}

// TestSettingsConfirmKeys covers the confirm dialog's keys: y takes the action, n and esc close
// it, enter presses the button in focus, which opens on the action, and tab and the arrows move
// the focus.
func TestSettingsConfirmKeys(t *testing.T) {
	t.Parallel()

	// tests lists key presses, whether the dialog closed after the last, and how often the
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
		})
	}
}

// TestSettingsConfirmDraw covers the confirm dialog drawn in the middle of the area above the
// player, as wide as its widest line needs: the title in its top border, the lines, and Cancel
// and the action, which take clicks, at its bottom right. It takes no outcome, paste or
// release.
func TestSettingsConfirmDraw(t *testing.T) {
	t.Parallel()

	taken := 0
	ask := confirmed(&taken)
	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)

	ask.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[11], "╭─ Remove ~/Music ─")
	assert.Contains(t, rows[13], removeFolderCopy)
	assert.Contains(t, rows[14], droppedTracksCopy)
	assert.Contains(t, rows[16], "Cancel    Remove")

	zones := cv.Zones()
	tags := make([]any, 0, len(zones))

	for _, zone := range zones {
		tags = append(tags, zone.Tag)
	}

	assert.Contains(t, tags, dialog.ControlZone{Index: confirmCancelControl})
	assert.Contains(t, tags, dialog.ControlZone{Index: confirmActionControl})

	cmd, closed := ask.Click(confirmActionControl)
	assert.Nil(t, cmd)
	assert.True(t, closed)
	assert.Equal(t, 1, taken)

	_, closed = ask.Click(confirmCancelControl)
	assert.True(t, closed)

	_, closed = ask.Click(5)
	assert.False(t, closed)

	_, closed, ok := ask.Land(scrobbleChangedMsg{})
	assert.False(t, closed)
	assert.False(t, ok)
	assert.Nil(t, ask.Paste("text"))

	ask.Release()
	require.Equal(t, 1, taken)
}
