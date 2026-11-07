// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// choiceNames returns the browsers of some choices by the names gofi records.
//
// Parameters:
//   - choices: the choices.
//
// Returns:
//   - []string: the names, in order.
func choiceNames(choices []browserChoice) []string {
	names := make([]string, 0, len(choices))
	for _, choice := range choices {
		names = append(names, choice.name)
	}

	return names
}

// TestBrowserChoices covers the browsers the picker offers. The ones found come first, then the
// rest, each group by name as the copy writes it. Safari shows on macOS alone. Before the browsers
// on the computer are known, every browser shows as not found and the picker starts on Firefox.
func TestBrowserChoices(t *testing.T) {
	t.Parallel()

	linux := browserChoices(accounts.BoardBrowsers(), "linux")
	assert.Equal(t, []string{
		"brave", "zen", "chrome", "chromium", "edge", "firefox", "floorp", "librewolf", "opera", "vivaldi",
		"waterfox", "whale",
	}, choiceNames(linux))
	assert.Equal(t, 0, startBrowser(linux), "the first found")
	assert.Equal(t, []string{accounts.BoardBraveProfile}, linux[0].profiles)

	mac := browserChoices(accounts.BoardBrowsers(), goosMac)
	assert.Contains(t, choiceNames(mac), "safari")

	none := browserChoices(nil, "linux")
	assert.False(t, none[startBrowser(none)].found)
	assert.Equal(t, fallbackBrowser, none[startBrowser(none)].name)
	assert.Equal(t, 0, startBrowser(nil))
}

// TestYouTubeLandBrowsers covers the browsers found landing. The picker moves to the first found
// while the user has not chosen one, and keeps the user's choice. The dialog stays as it is when
// the browsers could not be listed.
func TestYouTubeLandBrowsers(t *testing.T) {
	t.Parallel()

	dlg, d := ytAdd(t, newFakeYouTube(t), youtubekind.ModeCookies)
	assert.Equal(t, fallbackBrowser, d.browserName())

	d.landBrowsers(&browsersMsg{err: errors.New("canceled"), owner: d, found: nil})
	assert.Equal(t, fallbackBrowser, d.browserName(), "a failed search changes nothing")

	d.landBrowsers(&browsersMsg{err: nil, owner: d, found: accounts.BoardBrowsers()})
	assert.Equal(t, "brave", d.browserName())

	d.focus = browserControl
	designtest.Keys(t, dlg, keymap.Right)
	assert.Equal(t, "zen", d.browserName())

	d.focus = profileControl
	designtest.Keys(t, dlg, keymap.Right)
	assert.Equal(t, accounts.BoardZenProfile, d.profileName())

	d.landBrowsers(&browsersMsg{err: nil, owner: d, found: accounts.BoardBrowsers()})
	assert.Equal(t, "zen", d.browserName(), "the user's choice stays")
	assert.Equal(t, accounts.BoardZenProfile, d.profileTitle())

	_, _, ok := dlg.Land(browsersMsg{err: nil, owner: nil, found: nil})
	assert.False(t, ok, "another dialog's browsers")

	d.browser = -1
	assert.Equal(t, fallbackBrowser, d.browserName())
	assert.Empty(t, d.profiles())
	assert.Empty(t, d.profileName())
}

// TestYouTubeMenuKeys covers the open menu's keys. Up and down move the cursor within the
// entries. Enter chooses the browser under it and closes the menu, which starts the profile on
// Last used. Esc closes the menu without choosing. Every other key waits.
func TestYouTubeMenuKeys(t *testing.T) {
	t.Parallel()

	dlg, d := browserMenuBoard(t)
	assert.Equal(t, 0, d.menu.cursor)

	designtest.Keys(t, dlg, keymap.Up, "x", keymap.Down, "j", "k", keymap.Down)
	assert.Equal(t, 2, d.menu.cursor)
	assert.True(t, d.menu.open, "other keys wait for the menu")

	d.profile = 1
	designtest.Keys(t, dlg, keymap.Enter)
	assert.False(t, d.menu.open)
	assert.Equal(t, "chrome", d.browserName())
	assert.Equal(t, lastUsed, d.profile)

	d.openMenu()
	designtest.Keys(t, dlg, keymap.Down, keymap.Esc)
	assert.False(t, d.menu.open)
	assert.Equal(t, "chrome", d.browserName(), "esc chooses nothing")

	d.menu = pickerMenu{control: browserControl, cursor: 99, open: true}
	designtest.Keys(t, dlg, keymap.Down, keymap.Down)
	assert.Equal(t, len(d.browsers)-1, d.menu.cursor)

	d.pick(99)
	assert.True(t, d.menu.open, "an entry the menu does not list chooses nothing")
}

// TestYouTubeProfileMenu covers the profile picker's menu. Last used comes first, then the chosen
// browser's profiles, none dimmed. It also covers a profile chosen from the menu.
func TestYouTubeProfileMenu(t *testing.T) {
	t.Parallel()

	dlg, d := browserMenuBoard(t)
	d.menu.open = false
	d.focus = profileControl

	names, dimmed := d.menuEntries(profileControl)
	assert.Equal(t, []string{lastUsedCopy, accounts.BoardBraveProfile}, names)
	assert.Equal(t, []bool{false, false}, dimmed)

	designtest.Keys(t, dlg, keymap.Enter, keymap.Down, keymap.Space)
	assert.Equal(t, accounts.BoardBraveProfile, d.profileName())

	designtest.Keys(t, dlg, keymap.Left, keymap.Left)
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

	_, d := browserMenuBoard(t)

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

	_, d := ytEdit(t, newFakeYouTube(t), youtubekind.Login{})
	assert.Equal(t, "brave", d.browserName())
}
