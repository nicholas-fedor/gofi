// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package call

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/signin"
	signinmocks "github.com/nicholas-fedor/gofi/internal/signin/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// shown is a dialog that shows, which takes its own starts.
type shown struct {
	// name tells two dialogs apart.
	name string
}

// The test dialog is a dialog.
var _ dialog.Dialog = (*shown)(nil)

// Draw draws nothing.
func (*shown) Draw(*canvas.Canvas, *layout.Rect, *style.Palette) {}

// Key handles no key.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
func (*shown) Key(string, string) (tea.Cmd, bool) { return nil, false }

// Click handles no click.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
func (*shown) Click(int) (tea.Cmd, bool) { return nil, false }

// Paste takes no paste.
//
// Returns:
//   - tea.Cmd: always nil.
func (*shown) Paste(string) tea.Cmd { return nil }

// Land takes nothing in.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
//   - bool: always false.
func (*shown) Land(tea.Msg) (tea.Cmd, bool, bool) { return nil, false, false }

// Release releases nothing.
func (*shown) Release() {}

// TestTestedCall covers a test's outcome returning the dialog that asked and the call's number.
func TestTestedCall(t *testing.T) {
	t.Parallel()

	dlg := &owner{name: "dialog"}

	owner, gen := TestedMsg{Owner: dlg, Gen: 3}.Call()
	assert.Same(t, dlg, owner)
	assert.Equal(t, uint64(3), gen)
}

// TestStartedCall covers a start's outcome returning the dialog that asked and the call's number.
func TestStartedCall(t *testing.T) {
	t.Parallel()

	dlg := &owner{name: "dialog"}

	owner, gen := StartedMsg{Owner: dlg, Gen: 4}.Call()
	assert.Same(t, dlg, owner)
	assert.Equal(t, uint64(4), gen)
}

// TestStray covers the starts Stray closes. The dialog of one closed or never named itself, and the
// other is of another dialog. The dialog that shows keeps its own, and any other message is no
// start.
func TestStray(t *testing.T) {
	t.Parallel()

	open := &shown{name: "open"}

	tests := []struct {
		// open is the dialog that shows, or nil.
		open dialog.Dialog
		// owner is the dialog the start names.
		owner any
		// name names the case.
		name string
		// closes reports whether the start's sign-in closes.
		closes bool
	}{
		{name: "closed dialog", open: nil, owner: open, closes: true},
		{name: "no owner", open: open, owner: nil, closes: true},
		{name: "another dialog", open: open, owner: &shown{name: "other"}, closes: true},
		{name: "own dialog", open: open, owner: open, closes: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			flow := signinmocks.NewMockFlow(t)
			if tt.closes {
				flow.EXPECT().Close().Return(nil).Once()
			}

			assert.True(t, Stray(StartedMsg{Flow: flow, Owner: tt.owner, Prompt: signin.Prompt{}}, tt.open))
		})
	}

	assert.False(t, Stray(tea.QuitMsg{}, open))
	assert.True(t, Stray(StartedMsg{Flow: nil, Owner: nil}, nil), "a start that failed has no sign-in to close")
}

// TestDrop covers a dropped start closing its sign-in, and a dropped message that is no start or
// has no sign-in changing nothing.
func TestDrop(t *testing.T) {
	t.Parallel()

	flow := signinmocks.NewMockFlow(t)
	flow.EXPECT().Close().Return(nil).Once()

	Drop(StartedMsg{Flow: flow})
	Drop(StartedMsg{Flow: nil})
	Drop(tea.QuitMsg{})
}
