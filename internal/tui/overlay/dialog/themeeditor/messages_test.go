// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestSavedMsgCall covers a save naming the editor that asked and the save's number.
func TestSavedMsgCall(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")

	owner, gen := ask.ThemeSavedMsg{Err: nil, Owner: editor, Saved: nil, Path: "", Gen: 3}.Call()
	assert.Same(t, editor, owner)
	assert.Equal(t, uint64(3), gen)
}
