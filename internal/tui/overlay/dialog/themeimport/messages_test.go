// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestCalls covers each of the import's calls naming the dialog that asked and the call's
// number. The dialog takes in its current call and drops its own earlier one. It leaves another
// dialog's call alone.
func TestCalls(t *testing.T) {
	t.Parallel()

	d, other := &Dialog{gen: 2}, &Dialog{gen: 2}

	for _, msg := range []tea.Msg{tickMsg{owner: d, gen: 2}, readMsg{owner: d, gen: 2}, ask.ThemeKeptMsg{Owner: d, Gen: 2}} {
		current, mine := dialog.Claim(d, 2, msg)
		assert.True(t, current, "%T", msg)
		assert.True(t, mine, "%T", msg)

		_, mine = dialog.Claim(other, 2, msg)
		assert.False(t, mine, "another dialog's %T", msg)
	}

	current, mine := dialog.Claim(d, 2, tickMsg{owner: d, gen: 1})
	assert.False(t, current, "an earlier call")
	assert.True(t, mine)
}
