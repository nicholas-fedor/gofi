// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// errToggle fails the controller's toggle.
var errToggle = errors.New("fake: toggle refused")

// TestPressed covers a key's message read without the TUI taking it.
//
// Space asks the controller to toggle. A refused toggle delivers a message. The frame does not show
// it, since the TUI is not handed the message. A toggle that succeeds delivers none.
func TestPressed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)
		before := r.Frame()

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(errToggle).Once()
		assert.NotNil(t, r.Pressed(keymap.Space))
		assert.Equal(t, before, r.Frame(), "the TUI is not handed the message")

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		assert.Nil(t, r.Pressed(keymap.Space))
	})
}
