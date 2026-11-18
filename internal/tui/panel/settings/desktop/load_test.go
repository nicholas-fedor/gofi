// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package desktop

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/doctor"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
)

// TestUpdate covers the desktop check and the terminals landing in the section, and a message
// the section did not ask for being left alone.
func TestUpdate(t *testing.T) {
	t.Parallel()

	state, _ := boardSection(t)
	state.check.done = false
	check := doctor.Check{Err: nil, Name: "desktop", Detail: settingstest.BoardDesktop, Warn: ""}

	cmd, ok := state.Update(CheckMsg{check: check})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.True(t, state.check.done)
	assert.Equal(t, check, state.check.check)

	_, ok = state.Update(TerminalsMsg{preferred: "foot", found: nil})
	assert.True(t, ok)
	assert.Equal(t, "foot", state.terminals.preferred)
	assert.Empty(t, state.terminals.found)

	_, ok = state.Update(struct{}{})
	assert.False(t, ok, "a message the section did not ask for")
}
