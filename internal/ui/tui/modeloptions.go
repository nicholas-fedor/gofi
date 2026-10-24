// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"
	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"
	soundclouddialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/soundcloud"
	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// subsonicServers adds the Subsonic servers the add flows ask for, signs in to them again, and
// edits them for the Sources view's Edit dialog.
type subsonicServers interface {
	subsonicdialog.Adder
	subsonicdialog.Editor
}

// jellyfinServers adds the Jellyfin servers the flows ask for, signs in to them again, and edits
// them for the Sources view's Edit dialog.
type jellyfinServers interface {
	jellyfindialog.Adder
	jellyfindialog.Editor
}

// plexServers links the Plex servers the flows ask for, links them again, and renames them for
// the Sources view's Edit dialog.
type plexServers interface {
	plexdialog.Linker
	plexdialog.Editor
}

// youtubeAdder checks yt-dlp for the YouTube dialogs, finds the browsers their picker offers,
// adds the YouTube sources they ask for, signs in to a source's Google account again, and edits a
// source. It hands back the source the TUI lists, and the tests fake it by hand.
type youtubeAdder interface {
	youtubedialog.Adder[roster.Source]
	youtubedialog.Editor[roster.Source]
}

// soundcloudAdder starts the sign-ins the SoundCloud dialogs ask for, adds the SoundCloud sources
// they approve, signs in to a source again, and renames one. It hands back the source the TUI
// lists, and the tests fake it by hand.
type soundcloudAdder interface {
	soundclouddialog.Adder[roster.Source]
	soundclouddialog.Renamer
}

// modelOptions configures [newModel].
type modelOptions struct {
	// Log receives errors.
	Log zerolog.Logger
	// Radio holds what the Radio view's dialogs and Browse work with.
	Radio RadioOptions
	// Admin changes the sources the Sources view lists and reads the details its cards show.
	Admin sourcesview.Admin
	// Subsonic adds, signs in to again and edits the Subsonic servers the dialogs ask for. A
	// model without it opens no add flow and edits no Subsonic server.
	Subsonic subsonicServers
	// Jellyfin adds, signs in to again and edits the Jellyfin servers the flows ask for, or is
	// nil.
	Jellyfin jellyfinServers
	// Plex links, links again and renames the Plex servers the flows ask for, or is nil.
	Plex plexServers
	// YouTube adds the YouTube sources the add flow asks for, or is nil to offer no YouTube.
	YouTube youtubeAdder
	// SoundCloud adds the SoundCloud sources the add flow asks for, signs in to them again and
	// renames them, or is nil to open none of those dialogs.
	SoundCloud soundcloudAdder
	// Secrets opens the secrets store before a flow that keeps credentials opens, or is nil to
	// open the flows at once.
	Secrets SecretsKeeper
	// ThemeFiles reads the theme files the Import theme dialog names and keeps the themes it
	// imports, or is nil to offer no import.
	ThemeFiles ThemeKeeper
	// Setup keeps the music folders the first run picks. A model without one shows no first
	// run.
	Setup LibrarySetup
	// Covers loads the album covers the art tiles draw. A model without it draws placeholders.
	Covers artwork.CoverLoader
	// Store is the open database, which the stations played and marked as favorites are looked
	// up in. A model without one marks no station Browse finds.
	Store *store.Store
	// FFmpeg is the ffmpeg decoder, or nil when ffmpeg is not installed, which the Radio view
	// shows for the stations only ffmpeg decodes.
	FFmpeg *audio.FFmpeg
	// Settings keeps the theme the Settings view keeps. A model without them keeps it for the
	// session only.
	Settings *settings.Settings
	// Playlists keeps gofi's own playlists, which the Playlists view lists first, or is nil to
	// list none.
	Playlists *playlists.Library
	// Favorites keeps the favorites, which the views mark and the Playlists view lists, or is nil
	// to keep none.
	Favorites *favorites.Library
	// History keeps the plays, which the Playlists view lists as Recently played, or is nil to
	// list none.
	History *history.Log
	// Stop stops gofi serve when the TUI is attached to it, or is nil.
	Stop func()
	// Hooks are what the Settings view reaches beyond the settings themselves.
	Hooks SettingsHooks
	// Theme is the ui.theme setting.
	Theme string
	// Appearance is the ui.appearance setting: auto, dark or light.
	Appearance string
	// Folder is the folder the first run offers, such as ~/Music, or "".
	Folder string
	// CoverArt is the ui.cover_art setting: auto, kitty, sixel or blocks.
	CoverArt string
	// Output is what the audio output plays through, which the Now playing view and the
	// Settings view name. The zero device leaves their rows out.
	Output audio.Device
	// Sources are the sources the TUI browses, in display order: the local files first, then
	// the servers by name. The first one is active at startup.
	Sources []roster.Source
	// Themes are the themes to choose from.
	Themes []*theme.Theme
	// Mouse is the ui.mouse setting: whether gofi takes the mouse, which it then hears in cell
	// motion mode. Off, the terminal keeps the mouse for its own selection.
	Mouse bool
	// Welcome shows the first run's Welcome dialog at startup, for a gofi with no music
	// folders and no servers whose first run was not dismissed.
	Welcome bool
}

// The adapters of the YouTube and SoundCloud managers serve their dialogs.
var (
	_ youtubeAdder    = roster.YouTubeAdmin{YouTubeManager: nil}
	_ soundcloudAdder = roster.SoundCloudAdmin{SoundCloudManager: nil}
)
