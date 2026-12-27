// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Search is the Search view as the TUI runs it in the open tab's place.
//
// It keeps its query and results while an artist opened from them shows, so esc can go back to
// them.
//
//nolint:iface // Declared with the view contract for the cover, which holds the Search view as it.
type Search interface {
	View

	// Box returns what the header's search box shows.
	Box() SearchBox
	// Close ends the search and hides the view, so it opens empty next time.
	Close()
	// Find starts a find of one kind of match in one source, which the view shows as it opens.
	Find(scope string, kind catalog.Kind)
	// FocusInput gives the focus to the search input.
	FocusInput()
	// Hide hides the view without ending the search, so its results can show again.
	Hide()
	// Holds reports whether the search still has a query and its results to show again.
	Holds() bool
	// Resume shows again the results the search still has, with the results in focus.
	Resume()
	// Showing reports whether the view shows.
	Showing() bool
	// Warms returns the item under the cursor, which the warms ready to start sooner.
	Warms() warm.Shown
}

// NowPlaying is the Now playing view as the TUI runs it in the open tab's place.
//
//nolint:iface // Declared with the view contract for the cover, which holds the Now playing view as it.
type NowPlaying interface {
	View

	// Close hides the view.
	Close()
	// Show shows the view and returns the command that fetches the lyrics, or nil when there are
	// none to fetch. The caller returns the command for the TUI to run.
	Show() tea.Cmd
	// Showing reports whether the view shows.
	Showing() bool
}

// Settings is the Settings view as the TUI runs it in the open tab's place.
//
//nolint:iface // Declared with the view contract for the cover, which holds the Settings view as it.
type Settings interface {
	View

	// Appearance returns the Appearance section, which the TUI hands the themes imported, saved,
	// and read elsewhere, and the terminal's appearance as it changes.
	Appearance() Appearance
	// OpenSection shows a section with the focus on its controls.
	OpenSection(section SettingsSection) tea.Cmd
	// OpenLog shows the Log section with the focus on it and the cursor on the newest entry of a
	// failure, or on the newest entry for "".
	OpenLog(failure string) tea.Cmd
}

// Appearance is the Settings view's Appearance section as the TUI tells it of the themes.
type Appearance interface {
	// Add lists a newly imported theme, previews it, and keeps it.
	Add(th *theme.Theme) tea.Cmd
	// Detect takes the terminal's appearance when it changes.
	Detect(appearance theme.Appearance)
	// Offer adds themes to the end of the theme list and leaves the pick and the cursor as they are.
	Offer(added []*theme.Theme)
	// Put lists a newly saved theme in place of the one of its name, paints with it, and keeps it.
	Put(th *theme.Theme) tea.Cmd
	// Revert puts back the theme the section previews when the preview was not kept, and reports
	// whether it put one back.
	Revert() bool
	// Stored takes the pick stored in the settings after a change made elsewhere.
	Stored(pick theme.Pick)
}

// SearchBox is what the Search view hands the header's search box to show.
type SearchBox struct {
	// ScopeTag is the tag the open box marks its scope with, whose clicks the Search view takes.
	ScopeTag any
	// Query is the search text, while the Search view shows.
	Query string
	// Scope names the sources the search asks, such as "all sources" or "Navidrome".
	Scope string
	// Kind names the kind of match a find is for, such as albums, or is "" for a search of every
	// kind.
	Kind string
	// Open reports whether the Search view shows, which turns the box into its input.
	Open bool
	// Typing reports whether the input has focus, which shows the caret.
	Typing bool
}
