// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestOutcomes covers an add, an edit and a rename each naming the dialog that asked and the call's
// number, so the dialog takes in its current call alone.
func TestOutcomes(t *testing.T) {
	t.Parallel()

	owner := new(int)

	current, mine := dialog.Claim(owner, 2, ServerAddedMsg{Owner: owner, Gen: 2})
	assert.True(t, current)
	assert.True(t, mine)

	current, mine = dialog.Claim(owner, 2, SourceEditedMsg{Owner: owner, Gen: 1})
	assert.False(t, current, "an earlier call's edit is dropped")
	assert.True(t, mine)

	current, mine = dialog.Claim(owner, 2, SourceRenamedMsg{Owner: owner, Gen: 2})
	assert.True(t, current)
	assert.True(t, mine)
}
