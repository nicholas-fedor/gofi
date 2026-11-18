// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast_test

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// errRefused is the failure of a controller call or a load in these tests.
var errRefused = errors.New("refused")

// fullRig returns a rig at the 120x36 board's size, showing the Queue board's queue.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
func fullRig(t *testing.T) *rig.Rig {
	t.Helper()

	r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
	r.Size(120, 36)
	r.Send(live.StateMsg(designtest.QueueState()))

	return r
}

// delivered runs cmd and returns the message it delivers.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - tea.Msg: the message, or nil for no command.
func delivered(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}

	return cmd()
}
