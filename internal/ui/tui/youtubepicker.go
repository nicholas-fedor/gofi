// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"cmp"
	"runtime"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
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
	// control is the picker the menu lists for, youtubeBrowserControl or youtubeProfileControl.
	control int
	// cursor is the position of the highlighted entry.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// youtubeBrowsersMsg delivers the browsers found on this computer, for the picker.
type youtubeBrowsersMsg struct {
	// err is why they could not be listed, or nil.
	err error
	// owner is the dialog that asked, which alone takes them.
	owner *youtubeDialog
	// found are the browsers, the ones found first.
	found []browsers.Found
}

// Copy and choices of the pickers.
const (
	// lastUsedCopy is the profile picker's first entry, the profile the browser used last, which
	// names no profile to yt-dlp.
	lastUsedCopy = "Last used"
	// lastUsed is the profile picker's place for lastUsedCopy.
	lastUsed = 0
	// fallbackBrowser is the browser the picker starts on when none is found.
	fallbackBrowser = "firefox"
	// safariBrowser is Safari, which only macOS offers.
	safariBrowser = "safari"
	// pickerKeysCopy is the dialog's key line while a picker has focus.
	pickerKeysCopy = "← → change · enter list"
)

// browserChoices returns the browsers the picker offers: every browser gofi reads cookies from,
// Safari on macOS alone, the ones found on this computer first and then the rest, each group by
// name.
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
//   - choices: the browsers, as browserChoices orders them.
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
func (d *youtubeDialog) browserName() string {
	if d.browser < 0 || d.browser >= len(d.browsers) {
		return fallbackBrowser
	}

	return d.browsers[d.browser].name
}

// keepCookies chooses an edited source's browser and profile, adding them to the picker when it
// does not offer them, such as a browser not found or a profile named by its folder.
//
// Parameters:
//   - cookies: the source's browser and profile.
func (d *youtubeDialog) keepCookies(cookies browsers.Cookies) {
	at := slices.IndexFunc(d.browsers, func(choice browserChoice) bool { return choice.name == cookies.Browser })
	if at < 0 {
		d.browsers = append(d.browsers, browserChoice{name: cookies.Browser, profiles: nil, found: false})
		at = len(d.browsers) - 1
	}

	d.browser, d.profile = at, lastUsed

	if cookies.Profile == "" {
		return
	}

	choice := &d.browsers[at]

	index := slices.Index(choice.profiles, cookies.Profile)
	if index < 0 {
		choice.profiles = append(choice.profiles, cookies.Profile)
		index = len(choice.profiles) - 1
	}

	d.profile = index + 1
}

// landBrowsers takes in the browsers found on this computer. The picker then starts on the first
// found, unless the user chose a browser or the dialog edits a source that reads a browser's
// cookies, whose browser and profile stay chosen. Browsers that could not be listed leave the
// picker as it is.
//
// Parameters:
//   - msg: the browsers found.
func (d *youtubeDialog) landBrowsers(msg *youtubeBrowsersMsg) {
	if msg.err != nil {
		return
	}

	kept := browsers.Cookies{Browser: d.browserName(), Profile: d.profileName()}

	d.browsers = browserChoices(msg.found, runtime.GOOS)

	if d.picked || d.had.Cookies != nil {
		d.keepCookies(kept)

		return
	}

	d.browser, d.profile = startBrowser(d.browsers), lastUsed
}

// menuEntries returns the entries of a picker's menu, with whether each is dimmed: the browsers,
// the ones not found dimmed, or the chosen browser's profiles after Last used.
//
// Parameters:
//   - control: the picker, youtubeBrowserControl or youtubeProfileControl.
//
// Returns:
//   - []string: the entries' names, as the picker shows them.
//   - []bool: whether each entry is dimmed.
func (d *youtubeDialog) menuEntries(control int) ([]string, []bool) {
	if control == youtubeBrowserControl {
		names, dimmed := make([]string, 0, len(d.browsers)), make([]bool, 0, len(d.browsers))

		for i := range d.browsers {
			names = append(names, browsers.Title(d.browsers[i].name))
			dimmed = append(dimmed, !d.browsers[i].found)
		}

		return names, dimmed
	}

	names := append([]string{lastUsedCopy}, d.profiles()...)

	return names, make([]bool, len(names))
}

// menuKey handles a key press while a picker's menu is open: up and down, or k and j, move the
// cursor, enter and space choose the entry under it and close the menu, and esc closes the menu
// without choosing. Every other key waits for the menu.
//
// Parameters:
//   - key: the key press.
func (d *youtubeDialog) menuKey(key string) {
	names, _ := d.menuEntries(d.menu.control)

	switch key {
	case keymap.Up, "k":
		d.menu.cursor = max(d.menu.cursor-1, 0)
	case keymap.Down, "j":
		d.menu.cursor = min(d.menu.cursor+1, len(names)-1)
	case keymap.Enter, keymap.Space:
		d.pick(d.menu.cursor)
	case keymap.Esc:
		d.menu.open = false
	default:
		// The menu waits for its own keys.
	}
}

// openMenu opens the menu of the picker in focus, with the cursor on its chosen entry.
func (d *youtubeDialog) openMenu() {
	cursor := d.profile
	if d.focus == youtubeBrowserControl {
		cursor = d.browser
	}

	d.menu = pickerMenu{control: d.focus, cursor: cursor, open: true}
}

// pick chooses an entry of the open menu and closes it. A new browser starts on Last used.
//
// Parameters:
//   - index: the entry's place in the menu.
func (d *youtubeDialog) pick(index int) {
	names, _ := d.menuEntries(d.menu.control)
	if index < 0 || index >= len(names) {
		return
	}

	d.menu.open = false
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	if d.menu.control == youtubeBrowserControl {
		if index != d.browser {
			d.browser, d.profile = index, lastUsed
		}

		d.picked = true

		return
	}

	d.profile = index
}

// pickStep changes the picker in focus by one entry for left, right and space, round at either
// end. A new browser starts on Last used.
//
// Parameters:
//   - key: the key press.
func (d *youtubeDialog) pickStep(key string) {
	count, at := len(d.browsers), d.browser
	if d.focus == youtubeProfileControl {
		count, at = len(d.profiles())+1, d.profile
	}

	switch key {
	case keymap.Left:
		at = (at - 1 + count) % count
	case keymap.Right, keymap.Space:
		at = (at + 1) % count
	default:
		return
	}

	d.status = form.Status{Text: "", Tone: form.ToneNone}

	if d.focus == youtubeProfileControl {
		d.profile = at

		return
	}

	d.browser, d.profile, d.picked = at, lastUsed, true
}

// profileName returns the chosen profile, as [browsers.NewCookies] takes it.
//
// Returns:
//   - string: the profile, or "" for the one the browser used last.
func (d *youtubeDialog) profileName() string {
	profiles := d.profiles()
	if d.profile <= lastUsed || d.profile > len(profiles) {
		return ""
	}

	return profiles[d.profile-1]
}

// profileTitle returns how the profile picker names the chosen profile.
//
// Returns:
//   - string: the profile, or Last used.
func (d *youtubeDialog) profileTitle() string {
	return cmp.Or(d.profileName(), lastUsedCopy)
}

// profiles returns the chosen browser's profiles on this computer.
//
// Returns:
//   - []string: the profiles, the default first.
func (d *youtubeDialog) profiles() []string {
	if d.browser < 0 || d.browser >= len(d.browsers) {
		return nil
	}

	return d.browsers[d.browser].profiles
}
