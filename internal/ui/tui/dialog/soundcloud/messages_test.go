// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestOutcomes covers each outcome naming the dialog that asked and the call's number.
func TestOutcomes(t *testing.T) {
	t.Parallel()

	d := New(deps(t, newFake(t)))
	t.Cleanup(d.Release)

	for _, msg := range []dialog.Outcome{
		AddedMsg[testSource]{Owner: d, Gen: 2},
		RenamedMsg{Owner: d, Gen: 2},
		startedMsg{owner: d, gen: 2},
		pastedMsg{owner: d, gen: 2},
	} {
		owner, gen := msg.Call()
		assert.Same(t, d, owner)
		assert.Equal(t, uint64(2), gen)
	}
}

// TestStopStrayStart covers a start whose dialog is open left listening for that dialog, a start
// whose dialog closed stopping, and a message that is no start left alone.
func TestStopStrayStart(t *testing.T) {
	t.Parallel()

	adder := newFake(t)
	d := NewSignIn(deps(t, adder), boardSource())
	t.Cleanup(d.Release)

	started := d.Open()()
	require.Len(t, adder.Links(), 1)

	redirect := adder.Links()[0].Redirect()

	assert.True(t, StopStrayStart(started, d))
	assert.True(t, designtest.Listening(t, redirect), "the open dialog takes in its own start")

	assert.True(t, StopStrayStart(started, nil))
	assert.False(t, designtest.Listening(t, redirect), "a start whose dialog closed stops listening")

	assert.False(t, StopStrayStart(tea.QuitMsg{}, d))
}
