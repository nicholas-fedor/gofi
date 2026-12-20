// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestThemeOutcomes covers a theme saved and a theme kept each returning the dialog that asked and
// the call's number. The dialog uses them to take in its current call alone.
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
