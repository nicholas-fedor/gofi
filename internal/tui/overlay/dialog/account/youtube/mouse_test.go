// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestYouTubeMenuHover covers the pointer over the open browser menu:
//   - the entry under it takes the menu's cursor, so enter chooses it.
//   - the menu's box, a control of the form, and a place past the last entry leave the cursor.
//   - a closed menu takes no hover.
func TestYouTubeMenuHover(t *testing.T) {
	t.Parallel()

	f := browserMenuBoard(t)
	assert.True(t, f.MenuOpen())

	f.Hover(menuItems + 1)
	assert.Equal(t, 1, f.menu.cursor)

	for _, at := range []int{menuControl, nameControl, menuItems + len(f.browsers), -1} {
		f.Hover(at)
		assert.Equal(t, 1, f.menu.cursor, "place %d is no entry", at)
	}

	youtubeKeys(t, f, keymap.Enter)
	assert.False(t, f.MenuOpen())
	assert.Equal(t, "zen", f.browserName(), "enter chose the entry under the pointer")

	f.Hover(menuItems)
	assert.Equal(t, pickerMenu{control: browserControl, cursor: 1, open: false}, f.menu, "a closed menu takes no hover")

	closed := ytAdd(t, newFakeYouTube(t), accounts.Ways{Cookies: true})
	assert.False(t, closed.MenuOpen())
}
