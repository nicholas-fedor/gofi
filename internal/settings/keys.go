// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
)

// Interface holds the TUI settings the TUI starts with.
type Interface struct {
	// Theme is the theme family, or one theme.
	Theme string
	// Appearance is the dark or light variant, or auto.
	Appearance string
	// CoverArt is how covers draw.
	CoverArt string
	// Mouse reports whether gofi takes the mouse.
	Mouse bool
	// Motion reports whether the TUI animates.
	Motion bool
}

// The settings of the local files: the music folders and how gofi updates their index.
const (
	// LocalPathsKey is the folders scanned for music.
	LocalPathsKey = "local.paths"
	// LocalWatchKey is whether the running gofi watches the music folders for changes.
	LocalWatchKey = "local.watch"
	// LocalPollKey is the minutes between checks of a music folder gofi cannot watch.
	LocalPollKey = "local.poll_minutes"
	// LibraryArticlesKey is the leading words names sort without, apart by spaces.
	LibraryArticlesKey = "library.articles"
)

// The TUI's settings.
const (
	// ThemeKey is the theme family, or one theme.
	ThemeKey = "ui.theme"
	// AppearanceKey is the dark or light variant, or auto to follow the terminal.
	AppearanceKey = "ui.appearance"
	// MouseKey is whether gofi takes the mouse, or leaves it to the terminal's own selection.
	MouseKey = "ui.mouse"
	// CoverArtKey is how covers draw.
	CoverArtKey = "ui.cover_art"
	// MotionKey is whether the TUI animates, such as toasts sliding in.
	MotionKey = "ui.motion"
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
	// EqualizerKey is whether the equalizer is on.
	EqualizerKey = "audio.equalizer"
	// EqualizerPreampKey is the equalizer's gain of the whole sound, in dB.
	EqualizerPreampKey = "audio.equalizer_preamp"
)

// The equalizer's ranges and band keys.
const (
	// equalizerRange is the range of the equalizer's preamp and band gains, in dB.
	equalizerRange = 12
	// equalizerBandPrefix starts the key of each of the equalizer's bands, which the band's name
	// ends, as in audio.equalizer_1k.
	equalizerBandPrefix = "audio.equalizer_"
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
	// podcastRefreshKey is the hours between refreshes of the podcasts' feeds.
	podcastRefreshKey = "podcasts.refresh_hours"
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

// refreshHoursMax is the longest wait between refreshes of the podcasts' feeds: a week.
const refreshHoursMax = 7 * 24

// audioDefs returns the settings of the audio output and ReplayGain.
//
// ReplayGain is off by default, so gofi plays every file as it is until the user turns it on.
// Libraries are often only partly tagged, and the tracks without gain data would then play
// louder than the tagged ones around them. The clip limit is on, because it only ever lowers a
// gain. The preamp and the fallback gain are 0 dB. A tagged track then plays at the ReplayGain
// reference, and an untagged one plays unchanged.
//
// Returns:
//   - []Def: the settings, in list order.
func audioDefs() []Def {
	gains := &bounds{Min: -gainRange, Max: gainRange}

	return []Def{
		{
			Key:     SampleRateKey,
			Doc:     "Output sample rate: auto plays each track at its own rate, or a rate in Hz",
			Kind:    kindString,
			Default: textAuto,
			Choices: []string{textAuto, "44100", "48000", "88200", "96000", "176400", "192000"},
			Bounds:  nil,
			Restart: true,
		},
		{
			Key:     ReplayGainKey,
			Doc:     "ReplayGain: off, track, album, or auto for album gain next to a same-album track in play order",
			Kind:    kindString,
			Default: "off",
			Choices: []string{"off", "track", "album", textAuto},
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     ReplayGainPreampKey,
			Doc:     "Gain in dB added to each track's ReplayGain, from -15 to 15",
			Kind:    kindFloat,
			Default: "0",
			Choices: nil,
			Bounds:  gains,
			Restart: false,
		},
		{
			Key:     ReplayGainClipKey,
			Doc:     "Whether ReplayGain is lowered where it would make a track's peak clip",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     ReplayGainFallbackKey,
			Doc:     "Gain in dB of tracks without ReplayGain data, from -15 to 15",
			Kind:    kindFloat,
			Default: "0",
			Choices: nil,
			Bounds:  gains,
			Restart: false,
		},
	}
}

// equalizerDefs returns the settings of the equalizer: whether it is on, its preamp, and the gain
// of each of its ten bands, lowest first. It is off by default, and every gain is 0 dB. Turning
// it on changes nothing until the user moves a band.
//
// Returns:
//   - []Def: the settings, in list order.
func equalizerDefs() []Def {
	gains := &bounds{Min: -equalizerRange, Max: equalizerRange}
	bands := make([]Def, 0, len(EqualizerBands))

	for i, band := range EqualizerBands {
		bands = append(bands, Def{
			Key:     band.Name(),
			Doc:     "The equalizer's gain in dB at " + bandFrequency(eq.Names()[i]) + ", from -12 to 12",
			Kind:    kindFloat,
			Default: "0",
			Choices: nil,
			Bounds:  gains,
			Restart: false,
		})
	}

	return append([]Def{
		{
			Key:     EqualizerKey,
			Doc:     "Whether the equalizer is on",
			Kind:    kindBool,
			Default: "false",
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     EqualizerPreampKey,
			Doc:     "The equalizer's gain in dB of the whole sound, from -12 to 12",
			Kind:    kindFloat,
			Default: "0",
			Choices: nil,
			Bounds:  gains,
			Restart: false,
		},
	}, bands...)
}

// equalizerBandKeys returns the keys of the equalizer's bands, lowest first, each named for its
// band.
//
// Returns:
//   - [eq.Bands]Key[float64]: the keys.
func equalizerBandKeys() [eq.Bands]Key[float64] {
	var keys [eq.Bands]Key[float64]

	for band, name := range eq.Names() {
		keys[band] = Key[float64]{name: equalizerBandPrefix + name}
	}

	return keys
}

// bandFrequency writes an equalizer band's frequency from the name its key ends with, such as
// 63 Hz for 63 and 2 kHz for 2k.
//
// Parameters:
//   - name: the band's name.
//
// Returns:
//   - string: the frequency with its unit.
func bandFrequency(name string) string {
	if kilo, ok := strings.CutSuffix(name, "k"); ok {
		return kilo + " kHz"
	}

	return name + " Hz"
}

// EqualizerKeys returns the names of the equalizer's settings, which a follower of the equalizer
// asks [Watcher.Changes] for.
//
// Returns:
//   - []string: the names, in list order.
func EqualizerKeys() []string {
	defs := equalizerDefs()
	names := make([]string, 0, len(defs))

	for _, def := range defs {
		names = append(names, def.Key)
	}

	return names
}

// Interface reads the TUI settings the TUI starts with.
//
// Parameters:
//   - ctx: bounds the reads.
//
// Returns:
//   - Interface: the settings.
//   - error: the first read that failed.
func (s *Settings) Interface(ctx context.Context) (Interface, error) {
	none := Interface{Theme: "", Appearance: "", CoverArt: "", Mouse: false, Motion: false}

	name, err := s.Get(ctx, ThemeKey)
	if err != nil {
		return none, fmt.Errorf("read theme: %w", err)
	}

	appearance, err := s.Get(ctx, AppearanceKey)
	if err != nil {
		return none, fmt.Errorf("read appearance: %w", err)
	}

	takesMouse, err := Get(ctx, s, mouse)
	if err != nil {
		return none, fmt.Errorf("read mouse: %w", err)
	}

	coverArt, err := s.Get(ctx, CoverArtKey)
	if err != nil {
		return none, fmt.Errorf("read cover art: %w", err)
	}

	animates, err := Get(ctx, s, Motion)
	if err != nil {
		return none, fmt.Errorf("read motion: %w", err)
	}

	return Interface{
		Theme: name.Text, Appearance: appearance.Text, CoverArt: coverArt.Text, Mouse: takesMouse, Motion: animates,
	}, nil
}

// FirstRunDue reports whether the settings make the first run due. They do when ui.first_run is
// on and gofi has no music folders. The first run also needs gofi to have no servers, which the
// caller checks.
//
// Parameters:
//   - ctx: bounds the reads.
//
// Returns:
//   - bool: whether the settings make the first run due.
//   - error: the read failure.
func (s *Settings) FirstRunDue(ctx context.Context) (bool, error) {
	on, err := Get(ctx, s, FirstRun)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", FirstRunKey, err)
	}

	folders, err := Get(ctx, s, LocalPaths)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", LocalPathsKey, err)
	}

	return on && len(folders) == 0, nil
}

// podcastDefs returns the settings of the podcasts. The running gofi refreshes each podcast's
// feed every 6 hours by default, which finds a daily show's new episode the same day without
// asking its server often.
//
// Returns:
//   - []Def: the settings, in list order.
func podcastDefs() []Def {
	return []Def{
		{
			Key:     podcastRefreshKey,
			Doc:     "Hours between refreshes of the podcasts' feeds while gofi runs, from 1 to 168",
			Kind:    kindInt,
			Default: "6",
			Choices: nil,
			Bounds:  &bounds{Min: 1, Max: refreshHoursMax},
			Restart: false,
		},
	}
}

// radioDefs returns the settings of internet radio. Playing a station found on radio-browser.info
// tells the directory it started, as its API documentation asks every app to. It does so until the
// user turns that off.
//
// Returns:
//   - []Def: the settings, in list order.
func radioDefs() []Def {
	return []Def{
		{
			Key:     ReportClicksKey,
			Doc:     "Whether playing a station from radio-browser.info tells radio-browser.info it started",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
	}
}
