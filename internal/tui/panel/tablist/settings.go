// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tablist

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// ThemeExporter writes a theme as gofi TOML, as gofi theme export does, for the Settings view's
// Export.
//
// Its calls run outside the update loop.
type ThemeExporter interface {
	// ExportTheme writes th and returns the path of the file.
	ExportTheme(ctx context.Context, th *theme.Theme) (string, error)
}

// SettingsThemes are the themes the Settings view picks from, and the pick it applies and keeps.
type SettingsThemes interface {
	// Apply paints the screen with a theme and an appearance, without keeping them.
	Apply(name, mode string)
	// Detected returns the appearance the terminal's background reports.
	Detected() theme.Appearance
	// KeepPick keeps a theme and an appearance in the settings.
	KeepPick(pick theme.Pick) tea.Cmd
	// Kept returns the theme and the appearance the settings keep.
	Kept() theme.Pick
	// List returns the themes to choose from.
	List() []*theme.Theme
}

// SettingsDeps is what the Settings view opens over beyond the other views.
type SettingsDeps struct {
	// Exporter writes the themes the Appearance section exports, or is nil to export none.
	Exporter ThemeExporter
	// Themes are the themes the Appearance section picks from.
	Themes SettingsThemes
	// Settings keep what the view changes, or are nil to keep the picks for the session only.
	Settings *settings.Settings
	// Hooks are what the view reaches beyond the settings themselves.
	Hooks settingsview.Hooks
}

// newSettings returns the Settings view on the theme settings in use, as they are when it opens.
//
// Parameters:
//   - deps: what the views are built over.
//   - rts: the runtimes the views run over.
//   - now: the Now playing view, which names the audio output the Playback section shows.
//   - sources: the Sources view, whose sources, music folders and activity the sections read.
//
// Returns:
//   - view.Settings: the view, which reads nothing until it opens.
//
//nolint:ireturn // The main panel holds the view as its contract.
func newSettings(
	deps *Deps, rts *active.Runtimes, now *nowplaying.State, sources settingsview.Sources,
) view.Settings {
	opts, themes := deps.Settings, deps.Settings.Themes
	built := settingsview.Deps{
		Store: nil, Lister: nil, Links: nil, Sources: sources, Scrobble: deps.Scrobble,
		Probe: opts.Hooks.Desktop, Terminals: opts.Hooks.Terminals, Platform: opts.Hooks.Platform,
		Exporter: opts.Exporter, KeepPick: nil,
		ServiceName: scrobble.LabelOf, Apply: themes.Apply,
		Dirs: opts.Hooks.Dirs, LogLevel: deps.Log.GetLevel().String(), Output: now.Output,
		Kept: themes.Kept(), Themes: themes.List(), Detected: themes.Detected(),
	}

	if opts.Settings != nil {
		built.Store, built.Lister, built.KeepPick = opts.Settings, opts.Settings, themes.KeepPick
	}

	if opts.Hooks.Scrobble != nil {
		built.Links = opts.Hooks.Scrobble
	}

	return settingsview.New(rts.Plain(), &built)
}
