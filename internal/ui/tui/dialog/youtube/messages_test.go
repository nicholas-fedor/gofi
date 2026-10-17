// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestOutcomes covers an add, a start and a tick each naming the dialog that asked and the
// call's number.
func TestOutcomes(t *testing.T) {
	t.Parallel()

	d := New(deps(t, newFakeYouTube(t)), youtube.ModeNone)

	for _, msg := range []dialog.Outcome{AddedMsg[testSource]{Owner: d, Gen: 2}, startedMsg{owner: d, gen: 2}, tickMsg{owner: d, gen: 2}} {
		owner, gen := msg.Call()
		assert.Same(t, d, owner)
		assert.Equal(t, uint64(2), gen)
	}
}
