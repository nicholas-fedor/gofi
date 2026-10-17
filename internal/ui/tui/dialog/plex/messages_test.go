// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestOutcomes covers the start, the approval and the tick each naming the dialog that asked and
// the call's number.
func TestOutcomes(t *testing.T) {
	t.Parallel()

	d := newDialog(t, designtest.NewPlex(t), designtest.Now, "")

	for _, msg := range []dialog.Outcome{startedMsg{owner: d, gen: 2}, approvedMsg{owner: d, gen: 2}, tickMsg{owner: d, gen: 2}} {
		owner, gen := msg.Call()
		assert.Same(t, d, owner)
		assert.Equal(t, uint64(2), gen)
	}
}
