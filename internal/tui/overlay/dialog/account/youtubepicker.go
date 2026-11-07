// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"cmp"
	"runtime"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// browserChoice is one browser the Add YouTube dialog's picker offers.
type browserChoice struct {
	// name is the browser by the name gofi records, such as brave.
	name string
	// profiles are the browser's profiles on this computer, the default first.
	profiles []string
	// found reports whether the browser keeps a profile on this computer.
	found bool
}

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
	// goosMac is macOS as [runtime.GOOS] names it, the one system yt-dlp reads Safari on.
	goosMac = "darwin"
	// lastUsedCopy is the profile picker's first entry, the profile the browser used last, which
	// names no profile to yt-dlp.
	lastUsedCopy = "Last used"
	// lastUsed is the profile picker's place for its Last used entry.
	lastUsed = 0
	// fallbackBrowser is the browser the picker starts on when none is found.
	fallbackBrowser = "firefox"
	// safariBrowser is Safari, which only macOS offers.
	safariBrowser = "safari"
	// pickerKeysCopy is the dialog's key line while a picker has focus.
	pickerKeysCopy = "← → change · enter list"
)

// browserChoices returns the browsers the picker offers: every browser gofi reads cookies from,
// with Safari on macOS alone. The ones found on this computer come first and then the rest, each
// group by name.
//
// Parameters:
//   - found: the browsers found, or nil before they are known, which offers every browser as not
//     found.
//   - goos: the system, as [runtime.GOOS] names it.
//
// Returns:
//   - []browserChoice: the browsers.
func browserChoices(found []browsers.Found, goos string) []browserChoice {
	if found == nil {
		for _, name := range slices.Concat(browsers.Names(), browsers.Forks()) {
			found = append(found, browsers.Found{Browser: name, Profiles: nil, Found: false})
		}
	}

	choices := make([]browserChoice, 0, len(found))

	for i := range found {
		if found[i].Browser == safariBrowser && goos != goosMac {
			continue
		}

		choices = append(choices, browserChoice{
			name: found[i].Browser, profiles: slices.Clone(found[i].Profiles), found: found[i].Found,
		})
	}

	slices.SortStableFunc(choices, func(first, second browserChoice) int {
		if first.found != second.found {
			if first.found {
				return -1
			}

			return 1
		}

		return cmp.Compare(strings.ToLower(browsers.Title(first.name)),
			strings.ToLower(browsers.Title(second.name)))
	})

	return choices
}

// startBrowser returns the browser the picker starts on: the first found, or Firefox when none
// is.
//
// Parameters:
//   - choices: the browsers, with the ones found on this computer first.
//
// Returns:
//   - int: the browser's place in choices.
func startBrowser(choices []browserChoice) int {
	if len(choices) > 0 && choices[0].found {
		return 0
	}

	return max(slices.IndexFunc(choices, func(choice browserChoice) bool { return choice.name == fallbackBrowser }), 0)
}

// browserName returns the chosen browser by the name gofi records.
//
// Returns:
//   - string: the browser, such as brave.
func (f *youTubeForm) browserName() string {
	if f.browser < 0 || f.browser >= len(f.browsers) {
		return fallbackBrowser
	}

	return f.browsers[f.browser].name
}

// keepCookies chooses an edited source's browser and profile, adding them to the picker when it
// does not offer them, such as a browser not found or a profile named by its folder.
//
// Parameters:
//   - cookies: the source's browser and profile.
func (f *youTubeForm) keepCookies(cookies browsers.Cookies) {
	at := slices.IndexFunc(f.browsers, func(choice browserChoice) bool { return choice.name == cookies.Browser })
	if at < 0 {
		f.browsers = append(f.browsers, browserChoice{name: cookies.Browser, profiles: nil, found: false})
		at = len(f.browsers) - 1
	}

	f.browser, f.profile = at, lastUsed

	if cookies.Profile == "" {
		return
	}

	choice := &f.browsers[at]

	index := slices.Index(choice.profiles, cookies.Profile)
	if index < 0 {
		choice.profiles = append(choice.profiles, cookies.Profile)
		index = len(choice.profiles) - 1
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

	f.browsers = browserChoices(msg.found, runtime.GOOS)

	if f.picked || f.had.Cookies != nil {
		f.keepCookies(kept)

		return
	}

	f.browser, f.profile = startBrowser(f.browsers), lastUsed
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
			names = append(names, browsers.Title(f.browsers[i].name))
			dimmed = append(dimmed, !f.browsers[i].found)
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

	return f.browsers[f.browser].profiles
}
