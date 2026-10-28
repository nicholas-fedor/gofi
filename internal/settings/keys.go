// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

// The settings of the local files: the music folders and how gofi keeps their index current.
const (
	// LocalPathsKey is the folders scanned for music.
	LocalPathsKey = "local.paths"
	// LocalWatchKey is whether the running gofi watches the music folders for changes.
	LocalWatchKey = "local.watch"
	// LocalPollKey is the minutes between checks of a music folder gofi cannot watch.
	LocalPollKey = "local.poll_minutes"
)

// The TUI's settings.
const (
	// ThemeKey is the theme family, or a single theme.
	ThemeKey = "ui.theme"
	// AppearanceKey is the dark or light variant, or auto to follow the terminal.
	AppearanceKey = "ui.appearance"
	// MouseKey is whether gofi takes the mouse, or leaves it to the terminal's own selection.
	MouseKey = "ui.mouse"
	// CoverArtKey is how covers draw.
	CoverArtKey = "ui.cover_art"
	// FirstRunKey is whether the first run shows while gofi has no music folders and no servers.
	FirstRunKey = "ui.first_run"
	// QActionKey is what q does in the TUI: close it and keep gofi playing, or quit gofi.
	QActionKey = "ui.q"
	// ResumeKey is whether the TUI of gofi serve opens as it was left, rather than afresh.
	ResumeKey = "ui.resume"
)

// The playback settings.
const (
	// SampleRateKey is the output sample rate: auto, or a rate in Hz.
	SampleRateKey = "audio.sample_rate"
	// ReplayGainKey is the ReplayGain mode: off, track, album or auto.
	ReplayGainKey = "audio.replaygain"
	// ReplayGainPreampKey is the gain added to ReplayGain's, in dB.
	ReplayGainPreampKey = "audio.replaygain_preamp"
	// ReplayGainClipKey is whether ReplayGain is lowered where it would make a track's peak clip.
	ReplayGainClipKey = "audio.replaygain_clip"
	// ReplayGainFallbackKey is the gain of a track without ReplayGain tags, in dB.
	ReplayGainFallbackKey = "audio.replaygain_fallback"
)

// The desktop's settings.
const (
	// NotificationsKey is whether a desktop notification shows when the track changes.
	NotificationsKey = "notifications.enabled"
	// TrayKey is whether gofi shows its tray icon.
	TrayKey = "desktop.tray"
	// AutostartKey is whether gofi starts in the background at login, as its systemd user service.
	AutostartKey = "desktop.autostart"
	// TerminalKey is the terminal the tray icon and the widget open gofi in: empty, a terminal's
	// desktop entry, or a command.
	TerminalKey = "desktop.terminal"
)

// The sources' settings.
const (
	// SecretsBackendKey is where gofi keeps credentials: the keyring or an encrypted file.
	SecretsBackendKey = "secrets.backend"
	// SearchLocalKey is the setting that keeps the music folders in a search of every source.
	SearchLocalKey = "search.local"
	// PodcastRefreshKey is the hours between refreshes of the podcasts' feeds.
	PodcastRefreshKey = "podcasts.refresh_hours"
	// ReportClicksKey is whether playing a station from radio-browser.info tells it the station started.
	ReportClicksKey = "radio.report_clicks"
)

// The scrobbling settings.
const (
	// ListenBrainzKey is whether plays go to ListenBrainz.
	ListenBrainzKey = "scrobble.listenbrainz"
	// LastfmKey is whether plays go to Last.fm.
	LastfmKey = "scrobble.lastfm"
	// ScrobbleServersKey is whether music servers hear of the plays of their own tracks.
	ScrobbleServersKey = "scrobble.servers"
)
