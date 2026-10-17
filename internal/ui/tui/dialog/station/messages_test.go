// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestCalls covers the add and the save of a station naming the dialog that asked and the
// call's number, so the dialog takes in its current call alone.
func TestCalls(t *testing.T) {
	t.Parallel()

	d := &Dialog{gen: 2}

	current, mine := dialog.Claim(d, 2, AddedMsg{Err: nil, Owner: d, Gen: 2})
	assert.True(t, current)
	assert.True(t, mine)

	current, mine = dialog.Claim(d, 2, SavedMsg{Err: nil, Owner: d, Gen: 1})
	assert.False(t, current, "an earlier save is dropped")
	assert.True(t, mine)
}
