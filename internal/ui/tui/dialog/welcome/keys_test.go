// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestWelcomeServerButtons covers the server buttons and Radio asking the caller for their
// dialogs.
func TestWelcomeServerButtons(t *testing.T) {
	t.Parallel()

	r := newRig(t)

	for control, want := range map[Control]Action{
		Navidrome: OpensNavidrome, Radio: OpensStation, Jellyfin: OpensJellyfin, Plex: OpensPlex,
	} {
		r.focusOn(t, control)

		_, action := r.dialog.Key(keymap.Enter, "")
		assert.Equal(t, want, action, "control %d", control)
	}
}

// TestWelcomePaste covers a folder pasted into the field in focus, which counts again, and a
// paste while a button has focus changing nothing.
func TestWelcomePaste(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	d := r.dialog

	assert.NotNil(t, d.Paste("/sub"))
	assert.Equal(t, "~/Music/sub", d.folders[0].Text())

	r.focusOn(t, Skip)
	assert.Nil(t, d.Paste("/more"))
	assert.Equal(t, "~/Music/sub", d.folders[0].Text())
}
