// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestYouTubeLandBrowsers covers the browsers found landing. The picker moves to the first found
// while the user has not chosen one, and keeps the user's choice. The dialog stays as it is when
// the browsers could not be listed.
func TestYouTubeLandBrowsers(t *testing.T) {
	t.Parallel()

	d := ytAdd(t, newFakeYouTube(t), accounts.Ways{Cookies: true})
	assert.Equal(t, browsers.FallbackBrowser, d.browserName())

	d.landBrowsers(&browsersMsg{err: errors.New("canceled"), owner: d, found: nil})
	assert.Equal(t, browsers.FallbackBrowser, d.browserName(), "a failed search changes nothing")

	d.landBrowsers(&browsersMsg{err: nil, owner: d, found: accounts.BoardBrowsers()})
	assert.Equal(t, "brave", d.browserName())

	d.focus = browserControl
	youtubeKeys(t, d, keymap.Right)
	assert.Equal(t, "zen", d.browserName())

	d.focus = profileControl
	youtubeKeys(t, d, keymap.Right)
	assert.Equal(t, accounts.BoardZenProfile, d.profileName())

	d.landBrowsers(&browsersMsg{err: nil, owner: d, found: accounts.BoardBrowsers()})
	assert.Equal(t, "zen", d.browserName(), "the user's choice stays")
	assert.Equal(t, accounts.BoardZenProfile, d.profileTitle())

	assert.False(t, d.Land(browsersMsg{err: nil, owner: nil, found: nil}), "another dialog's browsers")

	d.browser = -1
	assert.Equal(t, browsers.FallbackBrowser, d.browserName())
	assert.Empty(t, d.profiles())
	assert.Empty(t, d.profileName())
}

// TestYouTubeMenuKeys covers the open menu's keys. Up and down move the cursor within the
// entries. Enter chooses the browser under it and closes the menu, which starts the profile on
// Last used. Esc closes the menu without choosing. Every other key waits.
func TestYouTubeMenuKeys(t *testing.T) {
	t.Parallel()

	d := browserMenuBoard(t)
	assert.Equal(t, 0, d.menu.cursor)

	youtubeKeys(t, d, keymap.Up, "x", keymap.Down, "j", "k", keymap.Down)
	assert.Equal(t, 2, d.menu.cursor)
	assert.True(t, d.menu.open, "other keys wait for the menu")

	d.profile = 1
	youtubeKeys(t, d, keymap.Enter)
	assert.False(t, d.menu.open)
	assert.Equal(t, "chrome", d.browserName())
	assert.Equal(t, lastUsed, d.profile)

	d.openMenu()
	youtubeKeys(t, d, keymap.Down, keymap.Esc)
	assert.False(t, d.menu.open)
	assert.Equal(t, "chrome", d.browserName(), "esc chooses nothing")

	d.menu = pickerMenu{control: browserControl, cursor: 99, open: true}
	youtubeKeys(t, d, keymap.Down, keymap.Down)
	assert.Equal(t, len(d.browsers)-1, d.menu.cursor)

	d.pick(99)
	assert.True(t, d.menu.open, "an entry the menu does not list chooses nothing")
}

// TestYouTubeProfileMenu covers the profile picker's menu. Last used comes first, then the chosen
// browser's profiles, none dimmed. It also covers a profile chosen from the menu.
func TestYouTubeProfileMenu(t *testing.T) {
	t.Parallel()

	d := browserMenuBoard(t)
	d.menu.open = false
	d.focus = profileControl

	names, dimmed := d.menuEntries(profileControl)
	assert.Equal(t, []string{lastUsedCopy, accounts.BoardBraveProfile}, names)
	assert.Equal(t, []bool{false, false}, dimmed)

	youtubeKeys(t, d, keymap.Enter, keymap.Down, keymap.Space)
	assert.Equal(t, accounts.BoardBraveProfile, d.profileName())

	youtubeKeys(t, d, keymap.Left, keymap.Left)
	assert.Equal(t, accounts.BoardBraveProfile, d.profileTitle(), "left goes round")

	browsers, gray := d.menuEntries(browserControl)
	assert.Equal(t, "Brave", browsers[0])
	assert.False(t, gray[0])
	assert.True(t, gray[2], "a browser not found is dimmed")
}

// TestYouTubeKeepCookies covers an edited source's browser and profile, added to the picker
// when the computer does not have them.
func TestYouTubeKeepCookies(t *testing.T) {
	t.Parallel()

	d := browserMenuBoard(t)

	d.keepCookies(browsers.Cookies{Browser: "brave", Profile: accounts.BoardBraveProfile})
	assert.Equal(t, "brave", d.browserName())
	assert.Equal(t, 1, d.profile)

	d.keepCookies(browsers.Cookies{Browser: "netsurf", Profile: "Profile 2"})
	assert.Equal(t, "netsurf", d.browserName())
	assert.Equal(t, "Profile 2", d.profileName())
}

// TestYouTubeEditStartsOnFound covers the Edit dialog of a source with no account, whose browser
// picker starts on the first browser found, as the Add dialog's does.
func TestYouTubeEditStartsOnFound(t *testing.T) {
	t.Parallel()

	d := ytEdit(t, newFakeYouTube(t), youtubelogin.Login{})
	assert.Equal(t, "brave", d.browserName())
}

// TestYouTubeScroll covers the wheel over the form. Each step moves the cursor of the open picker's
// menu. With no menu open it changes nothing.
func TestYouTubeScroll(t *testing.T) {
	t.Parallel()

	f := browserMenuBoard(t)
	f.Scroll(keymap.Down)
	f.Scroll(keymap.Down)
	f.Scroll(keymap.Up)
	assert.Equal(t, 1, f.menu.cursor)
	assert.True(t, f.menu.open, "the wheel chooses nothing")

	f.menu.open = false
	f.Scroll(keymap.Down)
	assert.Equal(t, 1, f.menu.cursor)
}
