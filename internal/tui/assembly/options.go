// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package assembly

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/keyring"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tablist"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// Controls is the part of the playback controller the TUI drives: the player's transport keys,
// and the plays and queue edits of the views.
type Controls interface {
	panelview.Player
	transport.Controls
}

// MusicLibrary keeps the music folders. It reads them for the Sources view. It keeps, counts and
// scans the folders the first run picks. Its calls run outside the update loop.
type MusicLibrary interface {
	welcomedialog.Setup

	// Folders reads the music folders.
	Folders(ctx context.Context) ([]string, error)
}

// ThemeKeeper keeps the themes the Import theme dialog imports and the themes the theme editor
// saves, and writes the themes the Settings view exports. It reads the themes directory again for
// a ui.theme the TUI does not know. Its calls run outside the update loop.
type ThemeKeeper interface {
	// KeepTheme keeps an imported theme, so the theme picker lists it from now on.
	KeepTheme(ctx context.Context, th *theme.Theme) error
	// CreateTheme keeps a theme the theme editor made, in a new file, and returns the file's
	// path.
	CreateTheme(ctx context.Context, th *theme.Theme) (string, error)
	// ReplaceTheme keeps a theme the theme editor changed, over its own file, and returns the
	// file's path.
	ReplaceTheme(ctx context.Context, th *theme.Theme) (string, error)
	// ExportTheme writes a theme as gofi TOML, as gofi theme export does, and returns the path
	// of the file.
	ExportTheme(ctx context.Context, th *theme.Theme) (string, error)
	// LoadThemes reads the themes the themes directory keeps, such as one gofi theme import kept
	// while the TUI runs.
	LoadThemes(ctx context.Context) ([]*theme.Theme, error)
}

// SourceList lists the sources gofi plays from, kept current as the user adds, edits and removes
// them, as [source.Registry] does.
type SourceList interface {
	// All returns the sources: the local files first, then the others by name.
	All() []source.Connection
	// Subscribe follows the sources: the channel receives what the registry lists now, then
	// after each change, until ctx ends.
	Subscribe(ctx context.Context) <-chan source.Listing
}

// ChangeSubscriber follows the changes made outside the TUI, as [changes.Bus] does.
type ChangeSubscriber interface {
	// Subscribe delivers the changes until ctx ends, then closes the channel.
	Subscribe(ctx context.Context) <-chan changes.Change
}

// RadioOptions configures the Radio view's listing, its dialogs and Browse.
type RadioOptions = tablist.RadioOptions

// SettingsHooks are what the Settings view reaches beyond the settings themselves, which the
// composition root fills.
type SettingsHooks = settingsview.Hooks

// YouTubeTools checks yt-dlp and finds the browsers yt-dlp reads cookies from, for the YouTube
// dialogs.
type YouTubeTools = youtube.Tools

// Options are what the TUI works with, and the TUI's New assembles it from them.
//
// They carry the sources startup connected and the keepers of what gofi keeps. The settings, the
// store, the directories in Hooks, the accounts, the backend reader and the music library are
// required. Every other interface is nil for a TUI that has none, whose views then offer nothing for
// it.
type Options struct {
	// Log receives errors.
	Log zerolog.Logger
	// Radio holds what the Radio view lists and its dialogs and Browse work with.
	Radio RadioOptions
	// Accounts lists, removes and puts in search the sources the Sources view lists.
	Accounts sourcesview.Accounts
	// Backend reads where credentials are kept, which the Sources view names.
	Backend sourcesview.Backend
	// Library reads the music folders the Sources view names, and keeps, counts and scans the
	// folders the first run picks.
	Library MusicLibrary
	// SignIn serves the add, sign-in and Edit dialogs. It signs in to the sources they ask for and
	// adds them. It also signs in to them again and edits them.
	SignIn accountdialog.Accounts
	// YouTube checks yt-dlp and finds the browsers for the YouTube dialogs.
	YouTube YouTubeTools
	// Secrets opens the secrets store before a flow that keeps credentials opens.
	Secrets keyringdialog.Keeper
	// ThemeFiles keeps the themes the Import theme dialog imports and the theme editor saves.
	ThemeFiles ThemeKeeper
	// ReadTheme reads the theme files the Import theme dialog names, as [importer.ReadTheme]
	// does. Without it, or without ThemeFiles, the dialog does not open.
	ReadTheme func(ctx context.Context, path string, taken []*theme.Theme) (*importer.Imported, error)
	// Covers loads the album covers the art tiles draw.
	Covers artwork.CoverLoader
	// Sources are the sources gofi plays from, which the TUI lists as each attach starts it.
	Sources SourceList
	// Events are the changes made outside the TUI, which the TUI follows for its lifetime, or
	// nil to follow none.
	Events ChangeSubscriber
	// FFmpeg is the ffmpeg decoder, or nil when ffmpeg is not installed, which the Radio view
	// shows for the stations only ffmpeg decodes.
	FFmpeg *ffmpeg.Decoder
	// Settings hold the ui settings the TUI starts with and follows, and keep what the Settings
	// view and the first run change.
	Settings *settings.Settings
	// Playlists keeps gofi's own playlists, which the Playlists view lists first.
	Playlists *playlists.Library
	// Favorites keeps the favorites, which the views mark and the Playlists view lists.
	Favorites *favorites.Library
	// History keeps the plays, which the Playlists view lists as Recently played.
	History *history.Log
	// Stop stops gofi serve, which the quit keys of an attached TUI call, or is nil when the TUI
	// is gofi itself and quitting it is quitting gofi.
	Stop func()
	// Hooks are what the Settings view reaches beyond the settings themselves.
	Hooks SettingsHooks
}

// The themes directory keeps the imported themes, and the changes bus delivers the changes made
// outside the TUI.
var (
	_ ThemeKeeper      = keeper.Keeper{}
	_ ChangeSubscriber = (*changes.Bus)(nil)
)
