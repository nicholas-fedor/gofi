// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"cmp"
	"runtime"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// pickerMenu is the menu of the browser or the profile picker, which enter on the picker opens.
type pickerMenu struct {
	// control is the picker the menu lists for, the browser picker or the profile picker.
	control int
	// cursor is the position of the highlighted entry.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// Copy and choices of the pickers.
const (
	// lastUsedCopy is the profile picker's first entry, the profile the browser used last, which
	// names no profile to yt-dlp.
	lastUsedCopy = "Last used"
	// lastUsed is the profile picker's place for its Last used entry.
	lastUsed = 0
	// pickerKeysCopy is the dialog's key line while a picker has focus.
	pickerKeysCopy = "← → change · enter list"
)

// browserName returns the chosen browser by the name gofi records.
//
// Returns:
//   - string: the browser, such as brave.
func (f *youTubeForm) browserName() string {
	if f.browser < 0 || f.browser >= len(f.browsers) {
		return browsers.FallbackBrowser
	}

	return f.browsers[f.browser].Name
}

// keepCookies chooses an edited source's browser and profile, adding them to the picker when it
// does not offer them, such as a browser not found or a profile named by its folder.
//
// Parameters:
//   - cookies: the source's browser and profile.
func (f *youTubeForm) keepCookies(cookies browsers.Cookies) {
	at := slices.IndexFunc(f.browsers, func(choice browsers.Choice) bool { return choice.Name == cookies.Browser })
	if at < 0 {
		f.browsers = append(f.browsers, browsers.Choice{Name: cookies.Browser, Profiles: nil, Found: false})
		at = len(f.browsers) - 1
	}

	f.browser, f.profile = at, lastUsed

	if cookies.Profile == "" {
		return
	}

	choice := &f.browsers[at]

	index := slices.Index(choice.Profiles, cookies.Profile)
	if index < 0 {
		choice.Profiles = append(choice.Profiles, cookies.Profile)
		index = len(choice.Profiles) - 1
	}

	f.profile = index + 1
}

// landBrowsers takes in the browsers found on this computer. The picker then starts on the first
// found, unless the user chose a browser or the dialog edits a source that reads a browser's
// cookies, whose browser and profile stay chosen. Browsers that could not be listed leave the
// picker as it is.
//
// Parameters:
//   - msg: the browsers found.
func (f *youTubeForm) landBrowsers(msg *browsersMsg) {
	if msg.err != nil {
		return
	}

	kept := browsers.Cookies{Browser: f.browserName(), Profile: f.profileName()}

	f.browsers = browsers.Choices(msg.found, runtime.GOOS)

	if f.picked || f.had.Cookies != nil {
		f.keepCookies(kept)

		return
	}

	f.browser, f.profile = browsers.StartChoice(f.browsers), lastUsed
}

// menuEntries returns the entries of a picker's menu, with whether each is dimmed: the browsers,
// the ones not found dimmed, or the chosen browser's profiles after Last used.
//
// Parameters:
//   - control: the browser picker or the profile picker.
//
// Returns:
//   - []string: the entries' names, as the picker shows them.
//   - []bool: whether each entry is dimmed.
func (f *youTubeForm) menuEntries(control int) ([]string, []bool) {
	if control == browserControl {
		names, dimmed := make([]string, 0, len(f.browsers)), make([]bool, 0, len(f.browsers))

		for i := range f.browsers {
			names = append(names, browsers.Title(f.browsers[i].Name))
			dimmed = append(dimmed, !f.browsers[i].Found)
		}

		return names, dimmed
	}

	names := append([]string{lastUsedCopy}, f.profiles()...)

	return names, make([]bool, len(names))
}

// menuKey handles a key press while a picker's menu is open. Up and down, or k and j, move the
// cursor. Enter and space choose the entry under it and close the menu. Esc closes the menu
// without choosing. Every other key waits for the menu.
//
// Parameters:
//   - key: the key press.
func (f *youTubeForm) menuKey(key string) {
	names, _ := f.menuEntries(f.menu.control)

	switch key {
	case keymap.Up, keymap.ListUp:
		f.menu.cursor = max(f.menu.cursor-1, 0)
	case keymap.Down, keymap.ListDown:
		f.menu.cursor = min(f.menu.cursor+1, len(names)-1)
	case keymap.Enter, keymap.Space:
		f.pick(f.menu.cursor)
	case keymap.Esc:
		f.menu.open = false
	default:
		// The menu waits for its own keys.
	}
}

// openMenu opens the menu of the picker in focus, with the cursor on its chosen entry.
func (f *youTubeForm) openMenu() {
	cursor := f.profile
	if f.focus == browserControl {
		cursor = f.browser
	}

	f.menu = pickerMenu{control: f.focus, cursor: cursor, open: true}
}

// pick chooses an entry of the open menu and closes it. A new browser starts on Last used.
//
// Parameters:
//   - index: the entry's place in the menu.
func (f *youTubeForm) pick(index int) {
	names, _ := f.menuEntries(f.menu.control)
	if index < 0 || index >= len(names) {
		return
	}

	f.menu.open = false
	f.clear()

	if f.menu.control == browserControl {
		if index != f.browser {
			f.browser, f.profile = index, lastUsed
		}

		f.picked = true

		return
	}

	f.profile = index
}

// pickStep changes the picker in focus by one entry for left, right and space, round at either
// end. A new browser starts on Last used.
//
// Parameters:
//   - key: the key press.
func (f *youTubeForm) pickStep(key string) {
	count, at := len(f.browsers), f.browser
	if f.focus == profileControl {
		count, at = len(f.profiles())+1, f.profile
	}

	switch key {
	case keymap.Left:
		at = (at - 1 + count) % count
	case keymap.Right, keymap.Space:
		at = (at + 1) % count
	default:
		return
	}

	f.clear()

	if f.focus == profileControl {
		f.profile = at

		return
	}

	f.browser, f.profile, f.picked = at, lastUsed, true
}

// profileName returns the chosen profile, as [browsers.NewCookies] takes it.
//
// Returns:
//   - string: the profile, or "" for the one the browser used last.
func (f *youTubeForm) profileName() string {
	profiles := f.profiles()
	if f.profile <= lastUsed || f.profile > len(profiles) {
		return ""
	}

	return profiles[f.profile-1]
}

// profileTitle returns how the profile picker names the chosen profile.
//
// Returns:
//   - string: the profile, or Last used.
func (f *youTubeForm) profileTitle() string {
	return cmp.Or(f.profileName(), lastUsedCopy)
}

// profiles returns the chosen browser's profiles on this computer.
//
// Returns:
//   - []string: the profiles, the default first.
func (f *youTubeForm) profiles() []string {
	if f.browser < 0 || f.browser >= len(f.browsers) {
		return nil
	}

	return f.browsers[f.browser].Profiles
}
