// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/advanced"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/appearance"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/desktop"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/library"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/scrobbling"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// section is a section of the Settings view, by its place in the section list.
type section int

// Lister reads every setting, as [settings.Settings] does.
type Lister interface {
	// List returns every setting's value, in registry order.
	List(ctx context.Context) ([]settings.Value, error)
}

// Sources is the Sources view as the Library and Sources sections read it.
type Sources interface {
	sources.Sources
	library.Activity
}

// Deps is what the Settings view reads, writes and drives outside itself. Each interface is nil
// for a TUI that has none, whose rows then show or do nothing.
type Deps struct {
	// Store keeps the changes the sections make, or is nil to keep them for the session only.
	Store settings.Setter
	// Lister reads the settings the sections show, or is nil to show the defaults.
	Lister Lister
	// Links reads how the scrobbling services are linked and unlinks them.
	Links scrobbling.Linker
	// Sources is the Sources view, whose sources, music folders and activity the sections
	// show.
	Sources Sources
	// Scrobble holds the scrobbler's latest report.
	Scrobble scrobbling.Reporter
	// Terminals finds the terminals the Terminal picker offers, or is nil to offer none.
	Terminals desktop.TerminalFinder
	// Exporter writes the theme under the cursor for Export….
	Exporter appearance.Exporter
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
	// Kept is the pick stored in the settings when the view opens.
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

// Hooks are what the Settings view reaches beyond the settings themselves.
//
// Each is nil, or the zero value, for a model that has none, whose rows then show or do nothing.
type Hooks struct {
	// Scanner scans the music folders for Rescan now.
	Scanner view.Scanner
	// Scrobble links and unlinks ListenBrainz and Last.fm, and reads how they are linked.
	Scrobble ScrobbleLinker
	// Terminals finds the terminals the Terminal picker offers, or is nil to offer none.
	Terminals desktop.TerminalFinder
	// Desktop checks the desktop's notification service, as gofi doctor does.
	Desktop doctor.DesktopProbe
	// Dirs are gofi's directories, whose themes directory holds the themes the user imported.
	Dirs dirs.Dirs
	// Platform is what the system supports, which decides the Desktop section's rows. Its zero
	// value supports nothing.
	Platform platform.Features
}

// ScrobbleLinker links ListenBrainz and Last.fm for the Settings view, and unlinks them, as the
// gofi scrobble commands do. Its calls run outside the update loop. Credentials go only to the
// secrets store, through the scrobble package's own link function.
type ScrobbleLinker interface {
	// ScrobbleStatuses reports each service's link, account and queued plays.
	ScrobbleStatuses(ctx context.Context) ([]scrobble.Status, error)
	// Begin starts a sign-in to a service with one of its methods.
	Begin(ctx context.Context, service, method string, in *signin.Inputs) (signin.Flow, error)
	// Link waits for the rest of a sign-in to a service, stores it and returns the account.
	Link(ctx context.Context, service string, flow signin.Flow) (string, error)
	// UnlinkScrobble removes a service's credentials, its link and its queued plays.
	UnlinkScrobble(ctx context.Context, service string) error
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
	rt *view.Runtime
	// values holds the settings the sections show, by key.
	values settings.Values
	// writes orders the writes of each setting the sections change.
	writes *settings.WriteQueue
	// edit is the text setting being edited in its field, or nil.
	edit *pane.FieldEdit
	// menu is the open picker menu, or nil.
	menu *pane.PickerMenu
	// playback is the Playback section.
	playback *playback.State
	// appearance is the Appearance section.
	appearance *appearance.State
	// library is the Library section.
	library *library.State
	// sources is the Sources section.
	sources *sources.State
	// advanced is the Advanced section.
	advanced *advanced.State
	// desktop is the Desktop section.
	desktop *desktop.State
	// scrobbling is the Scrobbling section.
	scrobbling *scrobbling.State
	// store keeps the changes the sections make, or is nil.
	store settings.Setter
	// lister reads the settings the sections show, or is nil.
	lister Lister
	// stops is each section's cursor, as its place among the lines the cursor stops on.
	stops [sectionCount]int
	// button is the button in focus on the cursor's line, among several.
	button int
	// section is the section the list's cursor is on, which shows at the right.
	section section
	// listFocus reports whether the section list has focus. Otherwise the section's controls do.
	listFocus bool
}

// Sections of the Settings view, in the order the list shows them, from 0.
const (
	// sectionPlayback is the sample rate, the output and ReplayGain.
	sectionPlayback section = iota
	// sectionLibrary is the music folders and their upkeep.
	sectionLibrary
	// sectionAppearance is the theme and the appearance.
	sectionAppearance
	// sectionSources is which sources a search asks.
	sectionSources
	// sectionScrobbling is ListenBrainz, Last.fm and the music servers.
	sectionScrobbling
	// sectionDesktop is the desktop notifications.
	sectionDesktop
	// sectionAdvanced is the mouse, cover art, the secrets store, the first run and gofi's
	// directories.
	sectionAdvanced
	// sectionCount is how many sections there are.
	sectionCount
)

// The settings store must list the settings the sections show, and the Settings view takes keys,
// messages and the pointer through the view contract.
//
// The view is the host of its sections, and the scrobbler's latest report is what the Scrobbling
// section reads of it. The linker links the scrobbling services.
var (
	_ Lister              = (*settings.Settings)(nil)
	_ view.Settings       = (*State)(nil)
	_ view.Appearance     = (*appearance.State)(nil)
	_ pane.Host           = (*State)(nil)
	_ scrobbling.Reporter = (*scrobble.Reports)(nil)
	_ ScrobbleLinker      = (*scrobble.Linker)(nil)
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
func New(rt *view.Runtime, deps *Deps) *State {
	state := &State{
		rt: rt, store: deps.Store, lister: deps.Lister, values: settings.DefaultValues(),
		writes:   settings.NewWriteQueue(),
		playback: nil, appearance: nil, library: nil, sources: nil, advanced: nil, desktop: nil, scrobbling: nil,
		edit: nil, menu: nil, stops: [sectionCount]int{}, button: 0, section: sectionAppearance, listFocus: false,
	}

	state.playback = playback.New(state, deps.Output)
	state.appearance = appearance.New(rt, &appearance.Deps{
		Exporter: deps.Exporter, KeepPick: deps.KeepPick, Apply: deps.Apply, Kept: deps.Kept, Themes: deps.Themes,
		Detected: deps.Detected,
	})
	state.library = library.New(state, deps.Sources)
	state.sources = sources.New(deps.Sources)
	state.advanced = advanced.New(state, deps.Dirs, deps.LogLevel)
	state.scrobbling = scrobbling.New(rt, state, &scrobbling.Deps{
		Links: deps.Links, Scrobble: deps.Scrobble, ServiceName: deps.ServiceName,
	})
	state.desktop = desktop.New(rt, state, &desktop.Deps{
		Probe: deps.Probe, Terminals: deps.Terminals, Platform: deps.Platform,
	})

	return state
}

// Appearance returns the Appearance section, which the caller gives the themes imported, saved
// and read elsewhere, and the terminal's appearance as it changes.
//
// Returns:
//   - view.Appearance: the section.
func (s *State) Appearance() view.Appearance { //nolint:ireturn // It satisfies view.Settings, which the cover holds.
	return s.appearance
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
	return []string{caption.SettingsLabel, s.crumb()}
}

// Focused returns the row the shared keys act on, which no line of the Settings view is.
//
// Returns:
//   - view.Row: the zero row.
//   - bool: always false.
func (s *State) Focused() (view.Row, bool) {
	return view.Row{}, false
}

// Help returns a group with no entries, which leaves the help overlay only the global groups to
// list over the view.
//
// Returns:
//   - keymap.Group: the empty group.
func (s *State) Help() keymap.Group {
	return keymap.Group{Title: "", Entries: nil}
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

// OpenSection shows a section with the focus on its controls, as the Local card's Edit button
// asks for the Library section.
//
// Parameters:
//   - section: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *State) OpenSection(section view.SettingsSection) tea.Cmd {
	switch section {
	case view.SettingsScrobbling:
		return s.enterSection(sectionScrobbling)
	case view.SettingsLibrary:
		return s.enterSection(sectionLibrary)
	default:
		return s.enterSection(sectionLibrary)
	}
}

// Resize fits the theme list to the main panel.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - tea.Cmd: nil, as fitting reads nothing.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	s.appearance.Resize(area)

	return nil
}

// crumb returns the name of the section the list's cursor is on, for the breadcrumb.
//
// Returns:
//   - string: the name, such as Playback.
func (s *State) crumb() string {
	return sectionNames()[s.section]
}

// enterSection shows a section and moves the focus to its controls, as enter does on it in the
// section list. The controls are the theme list of the Appearance section and the cursor's line
// of the others.
//
// Parameters:
//   - at: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *State) enterSection(at section) tea.Cmd {
	cmd := s.showSection(at)

	s.listFocus = false
	if at == sectionAppearance {
		s.appearance.FocusThemes()
	}

	return cmd
}

// showSection shows a section at the right.
//
// The Scrobbling section reads how the services are linked each time it shows, and the Desktop
// section reads what it shows the first time.
//
// Parameters:
//   - at: the section.
//
// Returns:
//   - tea.Cmd: what the section reads as it shows, or nil.
func (s *State) showSection(at section) tea.Cmd {
	if at == s.section {
		return nil
	}

	s.section, s.button = at, 0

	switch at {
	case sectionScrobbling:
		return s.scrobbling.LoadLinks()
	case sectionDesktop:
		return s.desktop.Show()
	case sectionPlayback, sectionLibrary, sectionAppearance, sectionSources, sectionAdvanced, sectionCount:
		return nil
	default:
		return nil
	}
}
