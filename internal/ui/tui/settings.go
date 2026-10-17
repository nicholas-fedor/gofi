// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// themeChoice is one row of the theme list.
type themeChoice struct {
	// theme is the theme the row picks.
	theme *theme.Theme
	// mode is the appearance the row names, such as dark.
	mode string
}

// settingsFocus is the control of the Appearance section that takes the movement keys.
type settingsFocus int

// settingsSection is a section of the Settings view, by its place in the section list.
type settingsSection int

// linkReader reads how the scrobbling services are linked, as the Settings view shows them.
type linkReader interface {
	// ScrobbleStatuses reports each service's link, account and queued plays.
	ScrobbleStatuses(ctx context.Context) ([]scrobble.Status, error)
}

// settingsLive is what the sections show that the rest of the model keeps or knows.
type settingsLive struct {
	// links reads how the scrobbling services are linked, or is nil.
	links linkReader
	// sources is the Sources view, whose sources, music folders and activity the sections show,
	// and whose admin puts a source in search.
	sources *sourcesview.State
	// scrobble is the scrobbler's latest report.
	scrobble *scrobbleState
	// probe checks the desktop's notification service, or is nil.
	probe doctor.DesktopProbe
	// dirs are gofi's directories.
	dirs dirs.Dirs
	// logLevel is the level gofi logs at, such as info.
	logLevel string
	// output is what the audio output plays through.
	output audio.Device
}

// settingsDeps is what the Settings view reads and drives.
type settingsDeps struct {
	// store keeps a pick once it is kept, and the changes the sections make, or is nil to keep
	// them for the session only.
	store settingSetter
	// lister reads the settings the sections show, or is nil to show the defaults.
	lister settingLister
	// apply paints the whole TUI with a pick at once. The parent sets its theme and appearance
	// options to name and mode and repaints.
	apply func(name, mode string)
	// run turns work into a command that runs outside the update loop, as the model's run does.
	run runFunc
	// live is what the sections show that the rest of the model keeps.
	live settingsLive
	// kept is the pick the settings hold when the view opens.
	kept themePick
	// themes are the themes to choose from, in display order.
	themes []*theme.Theme
	// detected is the terminal's appearance, which auto follows.
	detected theme.Appearance
}

// settingsState is the state of the Settings view: the section list at the left and the section
// under its cursor at the right, with the focus on one of them. In the Appearance section the
// cursor previews the theme under it at once, enter keeps the pick and esc puts back the kept
// one. The other sections change the settings at once.
type settingsState struct {
	// store keeps a pick once it is kept, and the changes the sections make, or is nil to keep
	// them for the session only.
	store settingSetter
	// lister reads the settings the sections show, or is nil.
	lister settingLister
	// apply paints the whole TUI with a pick.
	apply func(name, mode string)
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// values holds the settings the sections show, by key.
	values settingValues
	// writes holds the settings with a write in flight, by key.
	writes map[string]*queuedWrite
	// live is what the sections show that the rest of the model keeps.
	live settingsLive
	// kept is the pick the settings hold.
	kept themePick
	// pick is the pick the TUI shows now, kept or not.
	pick themePick
	// chosen is the ui.appearance value last chosen with the appearance choice, which a pick
	// made in the theme list starts from.
	chosen string
	// desktop is the desktop check, once it ran.
	desktop desktopCheck
	// choices are the rows of the theme list.
	choices []themeChoice
	// links reports how the scrobbling services are linked, once read.
	links []scrobble.Status
	// resolver finds the theme a pick paints with.
	resolver themeResolver
	// stops holds each section's cursor, as its place among the lines the cursor stops on.
	stops [sectionCount]int
	// list is the cursor and scroll position of the theme list.
	list paging.Position
	// rows is how many theme rows fit in the panel.
	rows int
	// button is the button in focus on the cursor's line, among several.
	button int
	// focus is the control of the Appearance section the movement keys move in.
	focus settingsFocus
	// section is the section the list's cursor is on, which shows at the right.
	section settingsSection
	// listFocus reports whether the section list has focus, rather than the section's controls.
	listFocus bool
}

// desktopCheck is the doctor's check of the desktop, which the Notifications section shows.
type desktopCheck struct {
	// check is the outcome, once it ran.
	check doctor.Check
	// asked reports whether the check was started.
	asked bool
	// done reports whether the check ended.
	done bool
}

// Controls of the Appearance section.
const (
	// focusThemes is the theme list.
	focusThemes settingsFocus = iota + 1
	// focusAppearance is the Auto, Dark and Light choice.
	focusAppearance
)

// Sections of the Settings view, in the order the list shows them, from 0.
const (
	// sectionPlayback is the sample rate, the output and ReplayGain.
	sectionPlayback settingsSection = iota
	// sectionLibrary is the music folders and their upkeep.
	sectionLibrary
	// sectionAppearance is the theme and the appearance.
	sectionAppearance
	// sectionSources is which sources a search asks.
	sectionSources
	// sectionScrobbling is ListenBrainz, Last.fm and the music servers.
	sectionScrobbling
	// sectionNotifications is the desktop notifications.
	sectionNotifications
	// sectionAdvanced is the mouse, cover art, the secrets store, the first run and gofi's
	// directories.
	sectionAdvanced
	// sectionCount is how many sections there are.
	sectionCount
)

// newSettingsState returns the Settings view on the Appearance section with the theme list
// focused and the cursor on the theme the kept pick paints with, the other sections showing the
// settings' defaults until they are read.
//
// Parameters:
//   - deps: the store, the lister, the paint and run funcs, what the sections show, the kept
//     pick, the themes and the terminal's appearance.
//
// Returns:
//   - *settingsState: the view, showing the kept pick.
func newSettingsState(deps *settingsDeps) *settingsState {
	choices := make([]themeChoice, 0, len(deps.themes))
	for _, each := range deps.themes {
		choices = append(choices, themeChoice{theme: each, mode: each.Appearance.String()})
	}

	state := &settingsState{
		store: deps.store, lister: deps.lister, apply: deps.apply, run: deps.run, values: defaultValues(),
		writes: map[string]*queuedWrite{},
		live:   deps.live, kept: deps.kept, pick: deps.kept, chosen: deps.kept.mode, choices: choices,
		links: nil, resolver: themeResolver{themes: slices.Clone(deps.themes), detected: deps.detected},
		desktop: desktopCheck{check: doctor.Check{Err: nil, Name: "", Detail: "", Warn: ""}, asked: false, done: false},
		stops:   [sectionCount]int{}, list: paging.Position{Cursor: 0, Offset: 0}, rows: len(choices), button: 0,
		focus: focusThemes, section: sectionAppearance, listFocus: false,
	}

	state.follow()

	return state
}

// crumb returns the name of the section the list's cursor is on, for the breadcrumb.
//
// Returns:
//   - string: the name, such as Playback.
func (s *settingsState) crumb() string {
	return settingsSections()[s.section]
}

// key handles a key press while the Settings view shows: the section list's keys while it has
// focus, and the shown section's keys otherwise.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view used the key. Esc in the section list, and every key the view has
//     no use for, are left to the parent.
func (s *settingsState) key(key string) (tea.Cmd, bool) {
	switch {
	case s.listFocus:
		return s.listKey(key)
	case s.section == sectionAppearance:
		return s.appearancePaneKey(key)
	default:
		return s.paneKey(key, s.lines())
	}
}

// lines returns the lines of the shown section's pane, and keeps the section's cursor on one
// of the lines it stops on.
//
// Returns:
//   - []paneLine: the lines, or nil for the Appearance section, which draws its own.
func (s *settingsState) lines() []paneLine {
	var lines []paneLine

	switch s.section {
	case sectionPlayback:
		lines = s.playbackLines()
	case sectionLibrary:
		lines = s.libraryLines()
	case sectionSources:
		lines = s.sourcesLines()
	case sectionScrobbling:
		lines = s.scrobbleLines()
	case sectionNotifications:
		lines = s.notifyLines()
	case sectionAdvanced:
		lines = s.advancedLines()
	case sectionAppearance, sectionCount:
		return nil
	default:
		return nil
	}

	at := s.sectionIndex()

	s.stops[at] = max(min(s.stops[at], len(paneStops(lines))-1), 0)

	return lines
}

// listKey handles a key press while the section list has focus: the list keys move between the
// sections, showing the one under the cursor, and enter or right opens it.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: what the shown section reads as it shows, or nil.
//   - bool: whether the view used the key. Esc closes the view, which the parent does.
func (s *settingsState) listKey(key string) (tea.Cmd, bool) {
	count := int(sectionCount)

	switch key {
	case keymap.Enter, keymap.Right, "l":
		return s.openSection(s.section), true
	case keymap.Left, "h":
		return nil, true
	case keymap.Esc:
		return nil, false
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		return s.showSection(settingsSection(paging.Moved(int(s.section), count, count, key))), true
	}
}

// openSection shows a section and moves the focus to its controls: the theme list of the
// Appearance section, and the cursor's line of the others.
//
// Parameters:
//   - section: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *settingsState) openSection(section settingsSection) tea.Cmd {
	cmd := s.showSection(section)

	s.listFocus = false
	if section == sectionAppearance {
		s.focus = focusThemes
	}

	return cmd
}

// paneFocus returns the control of the Appearance section that has focus.
//
// Returns:
//   - settingsFocus: the control, or 0 while the section list has focus.
func (s *settingsState) paneFocus() settingsFocus {
	if s.listFocus {
		return 0
	}

	return s.focus
}

// resize fits the theme list to a main panel of height rows.
//
// Parameters:
//   - height: the height of the main panel, border included.
func (s *settingsState) resize(height int) {
	s.rows = themeRows(height, len(s.choices))
	s.list.Offset = s.scroll(s.rows)
}

// sectionIndex returns the shown section's place in the list.
//
// Returns:
//   - int: the place.
func (s *settingsState) sectionIndex() int {
	return max(min(int(s.section), int(sectionCount)-1), 0)
}

// showSection shows a section at the right. The Scrobbling section reads how the services are
// linked each time it shows, and the Notifications section runs the desktop check the first
// time.
//
// Parameters:
//   - section: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *settingsState) showSection(section settingsSection) tea.Cmd {
	if section == s.section {
		return nil
	}

	s.section, s.button = section, 0

	switch section {
	case sectionScrobbling:
		return s.loadLinks()
	case sectionNotifications:
		return s.checkDesktop()
	case sectionPlayback, sectionLibrary, sectionAppearance, sectionSources, sectionAdvanced, sectionCount:
		return nil
	default:
		return nil
	}
}
