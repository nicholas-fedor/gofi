// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// signInTracks lists its albums but loads no album's tracks, as a server that refused its token
// does once the listing showed.
type signInTracks struct {
	*library.AlbumsBrowser
}

// errRefused is the failure of a controller call or a load in these tests.
var errRefused = errors.New("refused")

// AlbumTracks fails as a server does that needs signing in to again.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - []catalog.Track: always nil.
//   - error: an error wrapping [source.ErrSignIn].
func (signInTracks) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, fmt.Errorf("load album: %w", source.ErrSignIn)
}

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

// delivered runs a command and returns the message it delivers.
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
