// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package live

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
)

// StateMsg delivers a new playback snapshot.
type StateMsg playback.State

// ScrobbleMsg delivers the scrobbler's latest report.
type ScrobbleMsg scrobble.Report

// SettingsMsg reports the theme and appearance the settings hold after a change of the settings,
// such as through gofi config set, which the running gofi writes itself.
type SettingsMsg struct {
	// Pick is the theme and appearance the settings hold now.
	Pick theme.Pick
}

// QuitsMsg reports the ui.q setting after a change of the settings, such as through the Settings
// view or gofi config set.
type QuitsMsg struct {
	// Quits reports whether q quits gofi serve rather than closing the TUI.
	Quits bool
}

// CoverArtMsg reports the ui.cover_art setting after a change of the settings, such as through
// the Settings view or gofi config set.
type CoverArtMsg struct {
	// Mode is the ui.cover_art value.
	Mode string
}

// LocalSearchMsg reports whether a search of every source asks the music folders, as the
// search.local setting holds it after a change of the settings.
type LocalSearchMsg struct {
	// On is the search.local value.
	On bool
}
