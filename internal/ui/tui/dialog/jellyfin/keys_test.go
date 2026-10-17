// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestJellyfinKeys covers the keys that close the dialog, esc and Cancel, and shift+tab moving
// the focus back round to Cancel.
func TestJellyfinKeys(t *testing.T) {
	t.Parallel()

	d := newTestDialog(t, designtest.NewJellyfin(t), nil)

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, quickCancelControl, d.focus.At)

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)
}
