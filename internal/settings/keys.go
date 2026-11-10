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

// audioDefs returns the settings of the audio output and ReplayGain.
//
// ReplayGain is off by default, so gofi plays every file as it is until the user turns it on.
// Libraries are often only partly tagged, and the tracks without gain data would then play
// louder than the tagged ones around them. The clip limit is on, because it only ever lowers a
// gain. The preamp and the fallback gain are 0 dB, so a tagged track plays at the ReplayGain
// reference and an untagged one plays unchanged.
//
// Returns:
//   - []Def: the settings, in list order.
func audioDefs() []Def {
	gains := &Bounds{Min: -gainRange, Max: gainRange}

	return []Def{
		{
			Key:     SampleRateKey,
			Doc:     "Output sample rate: auto plays each track at its own rate, or a rate in Hz",
			Kind:    KindString,
			Default: textAuto,
			Choices: []string{textAuto, "44100", "48000", "88200", "96000", "176400", "192000"},
			Bounds:  nil,
			Restart: true,
		},
		{
			Key:     ReplayGainKey,
			Doc:     "ReplayGain: off, track, album, or auto for album gain next to a same-album track in play order",
			Kind:    KindString,
			Default: "off",
			Choices: []string{"off", "track", "album", textAuto},
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     ReplayGainPreampKey,
			Doc:     "Gain in dB added to each track's ReplayGain, from -15 to 15",
			Kind:    KindFloat,
			Default: "0",
			Choices: nil,
			Bounds:  gains,
			Restart: false,
		},
		{
			Key:     ReplayGainClipKey,
			Doc:     "Whether ReplayGain is lowered where it would make a track's peak clip",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     ReplayGainFallbackKey,
			Doc:     "Gain in dB of tracks without ReplayGain data, from -15 to 15",
			Kind:    KindFloat,
			Default: "0",
			Choices: nil,
			Bounds:  gains,
			Restart: false,
		},
	}
}
