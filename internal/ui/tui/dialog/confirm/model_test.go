// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
)

// TestNew covers a confirm dialog as it opens. Its title and lines are as given, kept apart from
// the caller's slice. The focus is on its action. It takes no outcome, and its release drops
// nothing.
func TestNew(t *testing.T) {
	t.Parallel()

	taken := 0
	lines := []Line{{Text: noScanCopy, Tone: theme.TextMuted}}
	ask := New("Remove ~/Music", removeCopy, lines, func() tea.Cmd {
		taken++

		return nil
	})

	lines[0].Text = "changed"

	assert.Equal(t, "Remove ~/Music", ask.Title())
	assert.Equal(t, []Line{{Text: noScanCopy, Tone: theme.TextMuted}}, ask.Lines())
	assert.Equal(t, ActionControl, ask.Focus())

	ask.Lines()[0].Text = "changed"
	assert.Equal(t, noScanCopy, ask.Lines()[0].Text, "the lines returned are a copy")

	_, closed, ok := ask.Land(tea.KeyPressMsg{})
	assert.False(t, closed)
	assert.False(t, ok)

	ask.Release()
	assert.Zero(t, taken)
}

// TestPanel covers a confirm dialog that shows over the main panel.
func TestPanel(t *testing.T) {
	t.Parallel()

	taken := 0
	panel := Panel{Dialog: confirmed(&taken)}

	panel.OverPanel()

	_, closed := panel.Key("y", "")
	assert.True(t, closed)
	assert.Equal(t, 1, taken)
}
