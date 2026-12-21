// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestOutcomes covers an add, an edit, and a rename each returning the dialog that asked and the
// call's number. The dialog uses them to take in its current call alone.
func TestOutcomes(t *testing.T) {
	t.Parallel()

	owner := new(int)

	asked, gen := ServerAddedMsg{Owner: owner, Gen: 2}.Call()
	assert.Same(t, owner, asked)
	assert.Equal(t, uint64(2), gen)

	asked, gen = SourceEditedMsg{Owner: owner, Gen: 1}.Call()
	assert.Same(t, owner, asked)
	assert.Equal(t, uint64(1), gen, "an earlier call's edit names its own number")

	asked, gen = SourceRenamedMsg{Owner: owner, Gen: 2}.Call()
	assert.Same(t, owner, asked)
	assert.Equal(t, uint64(2), gen)
}
