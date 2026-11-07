// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// Section is a section of the Settings view, by its place in the section list.
type Section int

// Setter stores one setting, as [settings.Settings] does.
type Setter interface {
	// Set validates args for key and stores the result.
	Set(ctx context.Context, key string, args []string) (settings.Value, error)
}

// Lister reads every setting, as [settings.Settings] does.
type Lister interface {
	// List returns every setting's value, in registry order.
	List(ctx context.Context) ([]settings.Value, error)
}

// Linker reads how the scrobbling services are linked, as the Scrobbling section shows them, and
// unlinks them.
type Linker interface {
	// ScrobbleStatuses reports each service's link, account and queued plays.
	ScrobbleStatuses(ctx context.Context) ([]scrobble.Status, error)
	// UnlinkScrobble removes a service's credentials, its link and its queued plays.
	UnlinkScrobble(ctx context.Context, service string) error
}

// Sources is the Sources view as the Library and Sources sections read it. It holds the sources it
// shows and how their cards say they are, and what the local files are doing. It also takes the
// change of a source's search, which its admin makes.
type Sources interface {
	// Sources returns every source the cards show, in display order.
	Sources() []sourcecard.Source
	// Badge returns the mark, the word and the color a source's card shows its status with.
	Badge(src *sourcecard.Source) sourcecard.Badge
	// Local returns what the local files are doing.
	Local() sourcecard.LocalActivity
	// ToggleSearch puts the source with key in search or leaves it out.
	ToggleSearch(key string) tea.Cmd
}

// Reporter holds the scrobbler's latest report, as the TUI keeps it.
type Reporter interface {
	// Report returns the latest report, or the zero report before the first one.
	Report() scrobble.Report
}

// Exporter writes a theme as gofi TOML, as gofi theme export does. Its calls run outside the
// update loop.
type Exporter interface {
	// ExportTheme writes th and returns the path of the file.
	ExportTheme(ctx context.Context, th *theme.Theme) (string, error)
}

// Deps is what the Settings view reads, writes and drives outside itself. Each interface is nil
// for a TUI that has none, whose rows then show or do nothing.
type Deps struct {
	// Store keeps the changes the sections make, or is nil to keep them for the session only.
	Store Setter
	// Lister reads the settings the sections show, or is nil to show the defaults.
	Lister Lister
	// Links reads how the scrobbling services are linked and unlinks them.
	Links Linker
	// Sources is the Sources view, whose sources, music folders and activity the sections
	// show.
	Sources Sources
	// Scrobble holds the scrobbler's latest report.
	Scrobble Reporter
	// Terminals finds the terminals the Terminal picker offers, or is nil to offer none.
	Terminals TerminalFinder
	// Exporter writes the theme under the cursor for Export….
	Exporter Exporter
	// Probe checks the desktop's notification service.
	Probe doctor.DesktopProbe
	// KeepPick keeps a pick in the settings, or is nil to keep it for the session only.
	KeepPick func(pick theme.Pick) tea.Cmd
	// ServiceName names a scrobbling service as the boards do, such as Last.fm.
	ServiceName func(service string) string
	// Apply paints the whole TUI with a pick at once. The caller sets its theme and appearance
	// to name and mode and repaints.
	Apply func(name, mode string)
	// Dirs are gofi's directories.
	Dirs dirs.Dirs
	// Kept is the pick the settings hold when the view opens.
	Kept theme.Pick
	// LogLevel is the level gofi logs at, such as info.
	LogLevel string
	// Output is what the audio output plays through.
	Output output.Device
	// Themes are the themes to choose from, in display order.
	Themes []*theme.Theme
	// Detected is the terminal's appearance, which auto follows.
	Detected theme.Appearance
	// Platform is what the system supports, which decides the Desktop section's rows.
	Platform platform.Features
}

// State is the state of the Settings view: the section list at the left and the section under
// its cursor at the right, with the focus on one of them. In the Appearance section the cursor
// previews the theme under it at once. Enter keeps the pick and esc puts back the kept one. The
// other sections change the settings at once.
//
// It holds no lock, so only the update loop may use it. Its calls run outside the loop and hand
// their outcome back as messages for Update.
type State struct {
	// rt is how the view's work runs.
	rt *panel.Runtime
	// values holds the settings the sections show, by key.
	values settingValues
	// writes holds the settings with a write in flight, by key.
	writes map[string]*queuedWrite
	// edit is the text setting being edited in its field, or nil.
	edit *fieldEdit
	// menu is the open Terminal menu, or nil.
	menu *pickerMenu
	// kept is the pick the settings hold.
	kept theme.Pick
	// pick is the pick the TUI shows now, kept or not.
	pick theme.Pick
	// chosen is the ui.appearance value last chosen with the appearance choice, which a pick
	// made in the theme list starts from.
	chosen string
	// desktop is the desktop check, once it ran.
	desktop desktopCheck
	// choices are the rows of the theme list.
	choices []themeChoice
	// links reports how the scrobbling services are linked, once read.
	links []scrobble.Status
	// terminals are the terminals the Terminal picker offers, once read.
	terminals terminalChoices
	// resolver finds the theme a pick paints with.
	resolver theme.Resolver
	// deps is what the view reads, writes and drives.
	deps Deps
	// stops holds each section's cursor, as its place among the lines the cursor stops on.
	stops [sectionCount]int
	// list is the cursor and scroll position of the theme list.
	list paging.Position
	// rows is how many theme rows fit in the panel.
	rows int
	// button is the button in focus on the cursor's line, among several.
	button int
	// focus is the control of the Appearance section the movement keys move in.
	focus appearanceFocus
	// section is the section the list's cursor is on, which shows at the right.
	section Section
	// listFocus reports whether the section list has focus, rather than the section's controls.
	listFocus bool
}

// themeChoice is one row of the theme list.
type themeChoice struct {
	// theme is the theme the row picks.
	theme *theme.Theme
	// mode is the appearance the row names, such as dark.
	mode string
}

// appearanceFocus is the control of the Appearance section that takes the movement keys.
type appearanceFocus int

// desktopCheck is the doctor's check of the desktop, which the Desktop section shows.
type desktopCheck struct {
	// check is the outcome, once it ran.
	check doctor.Check
	// asked reports whether the check was started.
	asked bool
	// done reports whether the check ended.
	done bool
}

// Sections of the Settings view, in the order the list shows them, from 0.
const (
	// SectionPlayback is the sample rate, the output and ReplayGain.
	SectionPlayback Section = iota
	// SectionLibrary is the music folders and their upkeep.
	SectionLibrary
	// SectionAppearance is the theme and the appearance.
	SectionAppearance
	// SectionSources is which sources a search asks.
	SectionSources
	// SectionScrobbling is ListenBrainz, Last.fm and the music servers.
	SectionScrobbling
	// SectionDesktop is the desktop notifications.
	SectionDesktop
	// SectionAdvanced is the mouse, cover art, the secrets store, the first run and gofi's
	// directories.
	SectionAdvanced
	// sectionCount is how many sections there are.
	sectionCount
)

// Controls of the Appearance section.
const (
	// focusThemes is the theme list.
	focusThemes appearanceFocus = iota + 1
	// focusAppearance is the Auto, Dark and Light choice.
	focusAppearance
)

// The settings store must keep and list the settings the sections show.
var (
	_ Setter = (*settings.Settings)(nil)
	_ Lister = (*settings.Settings)(nil)
)

// New returns the Settings view on the Appearance section, with the theme list focused and the
// cursor on the theme the kept pick paints with. The other sections show the settings' defaults
// until they are read.
//
// Parameters:
//   - rt: how the view's work runs.
//   - deps: what the view reads, writes and drives, the kept pick, the themes and the
//     terminal's appearance.
//
// Returns:
//   - *State: the view, showing the kept pick, which reads nothing until Open is called.
func New(rt *panel.Runtime, deps *Deps) *State {
	choices := make([]themeChoice, 0, len(deps.Themes))
	for _, each := range deps.Themes {
		choices = append(choices, themeChoice{theme: each, mode: each.Appearance.String()})
	}

	state := &State{
		rt: rt, deps: *deps, values: defaultValues(), writes: map[string]*queuedWrite{},
		kept: deps.Kept, pick: deps.Kept, chosen: deps.Kept.Mode, choices: choices,
		links: nil, resolver: theme.Resolver{Themes: slices.Clone(deps.Themes), Detected: deps.Detected},
		desktop: desktopCheck{check: doctor.Check{Err: nil, Name: "", Detail: "", Warn: ""}, asked: false, done: false},
		edit:    nil, menu: nil,
		terminals: terminalChoices{preferred: "", found: nil, asked: false},
		stops:     [sectionCount]int{}, list: paging.Position{Cursor: 0, Offset: 0}, rows: len(choices), button: 0,
		focus: focusThemes, section: SectionAppearance, listFocus: false,
	}

	state.follow()

	return state
}

// Art returns no art tiles, since the Settings view shows no cover.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - []artwork.Want: always nil.
func (s *State) Art(layout.Rect) []artwork.Want {
	return nil
}

// Crumbs returns the view's place: its title, then the section under its list's cursor.
//
// Returns:
//   - []string: the place.
func (s *State) Crumbs() []string {
	return []string{caption.SettingsLabel, s.Crumb()}
}

// Focused returns the row the shared keys act on, which no line of the Settings view is.
//
// Returns:
//   - panel.Row: the zero row.
//   - bool: always false.
func (s *State) Focused() (panel.Row, bool) {
	return panel.Row{}, false
}

// Marked appends no keys, since the Settings view shows no favorite's mark.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys as they are.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	return keys
}

// Menu reports whether a picker's menu shows, which then takes the keys and the clicks.
//
// Returns:
//   - bool: whether it does.
func (s *State) Menu() bool {
	return s.menu != nil
}

// OpenSection shows a section and moves the focus to its controls, as enter does on it in the
// section list. The controls are the theme list of the Appearance section and the cursor's line
// of the others.
//
// Parameters:
//   - section: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *State) OpenSection(section Section) tea.Cmd {
	cmd := s.showSection(section)

	s.listFocus = false
	if section == SectionAppearance {
		s.focus = focusThemes
	}

	return cmd
}

// Resize fits the theme list to the main panel.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - tea.Cmd: nil, as fitting reads nothing.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	s.rows = themeRows(area.Height, len(s.choices))
	s.list.Offset = s.listOffset(s.rows)

	return nil
}

// lines returns the lines of the shown section's pane, and keeps the section's cursor on one
// of the lines it stops on.
//
// Returns:
//   - []paneLine: the lines, or nil for the Appearance section, which draws its own.
func (s *State) lines() []paneLine {
	var lines []paneLine

	switch s.section {
	case SectionPlayback:
		lines = s.playbackLines()
	case SectionLibrary:
		lines = s.libraryLines()
	case SectionSources:
		lines = s.sourcesLines()
	case SectionScrobbling:
		lines = s.scrobbleLines()
	case SectionDesktop:
		lines = s.desktopLines()
	case SectionAdvanced:
		lines = s.advancedLines()
	case SectionAppearance, sectionCount:
		return nil
	default:
		return nil
	}

	at := s.sectionIndex()

	s.stops[at] = max(min(s.stops[at], len(paneStops(lines))-1), 0)

	return lines
}

// paneFocus returns the control of the Appearance section that has focus.
//
// Returns:
//   - appearanceFocus: the control, or 0 while the section list has focus.
func (s *State) paneFocus() appearanceFocus {
	if s.listFocus {
		return 0
	}

	return s.focus
}

// sectionIndex returns the shown section's place in the list.
//
// Returns:
//   - int: the place.
func (s *State) sectionIndex() int {
	return max(min(int(s.section), int(sectionCount)-1), 0)
}

// setOutput takes what the audio output plays through now. The Output row of the Playback section
// names it, such as the rate an output that follows the tracks' rates switched to.
//
// Parameters:
//   - device: the output.
func (s *State) setOutput(device output.Device) {
	s.deps.Output = device
}

// showSection shows a section at the right. The Scrobbling section reads how the services are
// linked each time it shows, and the Desktop section runs the desktop check the first
// time.
//
// Parameters:
//   - section: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *State) showSection(section Section) tea.Cmd {
	if section == s.section {
		return nil
	}

	s.section, s.button = section, 0

	switch section {
	case SectionScrobbling:
		return s.LoadLinks()
	case SectionDesktop:
		if !s.deps.Platform.Integrations {
			return nil
		}

		return tea.Batch(s.checkDesktop(), s.loadTerminals())
	case SectionPlayback, SectionLibrary, SectionAppearance, SectionSources, SectionAdvanced, sectionCount:
		return nil
	default:
		return nil
	}
}
