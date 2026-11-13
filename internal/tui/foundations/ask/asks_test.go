// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAsk covers an ask's command delivering the ask itself, as the TUI then takes it in.
func TestAsk(t *testing.T) {
	t.Parallel()

	cmd := Ask(AddSourceMsg{Kind: "subsonic"})
	require.NotNil(t, cmd)
	assert.Equal(t, AddSourceMsg{Kind: "subsonic"}, cmd())
}

// TestThemeOutcomes covers a theme saved and a theme kept each naming the dialog that asked and
// the call's number, so the dialog takes in its current call alone.
func TestThemeOutcomes(t *testing.T) {
	t.Parallel()

	owner := new(int)

	asked, gen := ThemeSavedMsg{Owner: owner, Gen: 3}.Call()
	assert.Same(t, owner, asked)
	assert.Equal(t, uint64(3), gen)

	asked, gen = ThemeKeptMsg{Owner: owner, Gen: 2}.Call()
	assert.Same(t, owner, asked)
	assert.Equal(t, uint64(2), gen)
}
