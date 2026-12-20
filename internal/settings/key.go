// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
	"slices"
	"strconv"
)

// Key names a setting whose decoded value has type T. A read through the key returns a value of
// that type.
type Key[T any] struct {
	// name is the setting's key, as the registry lists it.
	name string
}

// Reading is one read of a typed setting.
type Reading[T any] struct {
	// Err is the read failure. Value and Default are zero when it is set.
	Err error
	// Value is the setting's value.
	Value T
	// Default reports whether the setting is unset, so Value is its default.
	Default bool
}

// Reader reads settings by key, as [Settings] does.
type Reader interface {
	// Get returns a setting's value, and whether it is the default.
	Get(ctx context.Context, key string) (Value, error)
}

// Watcher reads settings and says when they change, as [Settings] does.
type Watcher interface {
	Reader
	// Changes returns a channel that receives a value after any of keys changes, or after any
	// setting changes when there are no keys. It is closed once ctx ends.
	Changes(ctx context.Context, keys ...string) <-chan struct{}
}

// The values of ui.q.
const (
	// qCloses is the ui.q value that makes "q" close the TUI and keep gofi serve playing.
	qCloses = "close"
	// quitsServe is the ui.q value that makes "q" quit gofi serve.
	quitsServe = "quit"
)

var _ Watcher = (*Settings)(nil)

// The typed keys.
var (
	// ReplayGain is the ReplayGain mode: off, track, album or auto.
	ReplayGain = Key[string]{name: ReplayGainKey}
	// ReplayGainPreamp is the gain added to ReplayGain's, in dB.
	ReplayGainPreamp = Key[float64]{name: ReplayGainPreampKey}
	// ReplayGainClip is whether ReplayGain is lowered where it would make a track's peak clip.
	ReplayGainClip = Key[bool]{name: ReplayGainClipKey}
	// ReplayGainFallback is the gain of a track without ReplayGain tags, in dB.
	ReplayGainFallback = Key[float64]{name: ReplayGainFallbackKey}
	// Equalizer is whether the equalizer is on.
	Equalizer = Key[bool]{name: EqualizerKey}
	// EqualizerPreamp is the equalizer's gain of the whole sound, in dB.
	EqualizerPreamp = Key[float64]{name: EqualizerPreampKey}
	// EqualizerBands are the gains of the equalizer's bands in dB, lowest first: the ISO octave
	// bands from 31 Hz to 16 kHz.
	EqualizerBands = [...]Key[float64]{
		{name: equalizerBandPrefix + equalizerBandNames[0]},
		{name: equalizerBandPrefix + equalizerBandNames[1]},
		{name: equalizerBandPrefix + equalizerBandNames[2]},
		{name: equalizerBandPrefix + equalizerBandNames[3]},
		{name: equalizerBandPrefix + equalizerBandNames[4]},
		{name: equalizerBandPrefix + equalizerBandNames[5]},
		{name: equalizerBandPrefix + equalizerBandNames[6]},
		{name: equalizerBandPrefix + equalizerBandNames[7]},
		{name: equalizerBandPrefix + equalizerBandNames[8]},
		{name: equalizerBandPrefix + equalizerBandNames[9]},
	}
	// equalizerBandNames are the frequencies of the equalizer's bands, as their keys end.
	equalizerBandNames = [...]string{"31", "63", "125", "250", "500", "1k", "2k", "4k", "8k", "16k"}
	// Autostart is whether gofi starts in the background at login, as its systemd user service.
	Autostart = Key[bool]{name: AutostartKey}
	// Notifications is whether gofi shows a desktop notification for each new track.
	Notifications = Key[bool]{name: NotificationsKey}
	// Tray is whether gofi shows its tray icon.
	Tray = Key[bool]{name: TrayKey}
	// ReportClicks is whether playing a station from radio-browser.info tells it the station
	// started.
	ReportClicks = Key[bool]{name: ReportClicksKey}
	// SampleRate is the output sample rate: auto, or a rate in Hz, which [ParseSampleRate] reads.
	SampleRate = Key[string]{name: SampleRateKey}
	// LocalPaths is the music folders, the folders scanned for music.
	LocalPaths = Key[[]string]{name: LocalPathsKey}
	// LocalWatch is whether the running gofi watches the music folders for changes.
	LocalWatch = Key[bool]{name: LocalWatchKey}
	// LocalPoll is the minutes between checks of a music folder gofi cannot watch.
	LocalPoll = Key[int]{name: LocalPollKey}
	// SearchLocal is whether a search of every source includes the music folders.
	SearchLocal = Key[bool]{name: SearchLocalKey}
	// LibraryArticles is the leading words names sort without, apart by spaces, as
	// [catalog.ParseArticles] reads them.
	LibraryArticles = Key[string]{name: LibraryArticlesKey}
	// Theme is the theme family, or one theme.
	Theme = Key[string]{name: ThemeKey}
	// Appearance is the dark or light variant, or auto to follow the terminal.
	Appearance = Key[string]{name: AppearanceKey}
	// mouse is whether gofi takes the mouse, or leaves it to the terminal's own selection.
	mouse = Key[bool]{name: MouseKey}
	// CoverArt is how covers draw.
	CoverArt = Key[string]{name: CoverArtKey}
	// Motion is whether the TUI animates, such as toasts sliding in.
	Motion = Key[bool]{name: MotionKey}
	// FirstRun is whether the first run shows while gofi has no music folders and no servers.
	FirstRun = Key[bool]{name: FirstRunKey}
	// qAction is what q does in the TUI: close it and keep gofi playing, or quit gofi.
	qAction = Key[string]{name: QActionKey}
	// Resume is whether the TUI of gofi serve opens as it was left, rather than afresh.
	Resume = Key[bool]{name: ResumeKey}
	// Terminal is the terminal the tray icon and the widget open gofi in: empty, a terminal's
	// desktop entry, or a command.
	Terminal = Key[string]{name: TerminalKey}
	// SecretsBackend is where gofi keeps credentials: the keyring or an encrypted file.
	SecretsBackend = Key[string]{name: SecretsBackendKey}
	// PodcastRefresh is the hours between refreshes of the podcasts' feeds.
	PodcastRefresh = Key[int]{name: podcastRefreshKey}
	// ListenBrainz is whether plays go to ListenBrainz.
	ListenBrainz = Key[bool]{name: ListenBrainzKey}
	// Lastfm is whether plays go to Last.fm.
	Lastfm = Key[bool]{name: LastfmKey}
	// ScrobbleServers is whether music servers hear of the plays of their own tracks.
	ScrobbleServers = Key[bool]{name: ScrobbleServersKey}
)

// Name returns the setting's key.
//
// Returns:
//   - string: the key, as the registry lists it.
func (k Key[T]) Name() string {
	return k.name
}

// Get returns a typed setting's value.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//   - key: the setting.
//
// Returns:
//   - T: the value, or its default while it is unset.
//   - error: a failure when the setting's kind does not decode to T, or the read failure.
//
//nolint:ireturn // T is the concrete type the key names, not an interface.
func Get[T any](ctx context.Context, cfg Reader, key Key[T]) (T, error) {
	reading := read(ctx, cfg, key)

	return reading.Value, reading.Err
}

// Put stores a typed setting's value, which the registry checks as [Settings.Set] checks text.
//
// Parameters:
//   - ctx: bounds the write.
//   - cfg: the settings.
//   - key: the setting.
//   - value: the value to store.
//
// Returns:
//   - error: a failure with the setting's key when the setting refuses the value, or the write
//     failure.
func Put[T any](ctx context.Context, cfg Setter, key Key[T], value T) error {
	_, err := cfg.Set(ctx, key.name, argsOf(value))

	return err //nolint:wrapcheck // Settings failures name the setting, and callers say what they saved.
}

// Watch follows a typed setting. The channel receives the setting's current value first, then
// its value after each change to it. A reader that is slower than the changes gets only the
// latest value. The channel is closed once ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//   - cfg: the settings.
//   - key: the setting.
//
// Returns:
//   - <-chan Reading[T]: the readings, with room for one.
func Watch[T any](ctx context.Context, cfg Watcher, key Key[T]) <-chan Reading[T] {
	changes := cfg.Changes(ctx, key.name)
	readings := make(chan Reading[T], 1)

	go func() {
		defer close(readings)

		for {
			offer(readings, read(ctx, cfg, key))

			select {
			case <-ctx.Done():
				return
			case _, ok := <-changes:
				if !ok {
					return
				}
			}
		}
	}()

	return readings
}

// read reads a typed setting once, with whether it is the default.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//   - key: the setting.
//
// Returns:
//   - Reading[T]: the value and whether it is the default, or the failure.
func read[T any](ctx context.Context, cfg Reader, key Key[T]) Reading[T] {
	var zero T

	value, err := cfg.Get(ctx, key.name)
	if err != nil {
		return Reading[T]{Err: err, Value: zero, Default: false}
	}

	decoded, err := value.Def.decode(value.Text)
	if err != nil {
		return Reading[T]{Err: err, Value: zero, Default: false}
	}

	typed, ok := decoded.(T)
	if !ok {
		return Reading[T]{Err: fmt.Errorf("%w: %s", errWrongKind, key.name), Value: zero, Default: false}
	}

	return Reading[T]{Err: nil, Value: typed, Default: value.Default}
}

// QuitsServe reads whether ui.q makes "q" quit gofi serve.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//
// Returns:
//   - bool: whether "q" quits gofi serve.
//   - error: the read failure.
func QuitsServe(ctx context.Context, cfg Reader) (bool, error) {
	action, err := Get(ctx, cfg, qAction)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", qAction.Name(), err)
	}

	return action == quitsServe, nil
}

// LocalSearch reads whether a search of every source includes the music folders.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//
// Returns:
//   - bool: the search.local value.
//   - error: the read failure.
func LocalSearch(ctx context.Context, cfg Reader) (bool, error) {
	on, err := Get(ctx, cfg, SearchLocal)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", SearchLocal.Name(), err)
	}

	return on, nil
}

// argsOf returns a typed value as the arguments [Settings.Set] parses: one per path for a list
// of paths, and the value's text otherwise.
//
// Parameters:
//   - value: the value.
//
// Returns:
//   - []string: the arguments.
func argsOf(value any) []string {
	switch value := value.(type) {
	case []string:
		return slices.Clone(value)
	case bool:
		return []string{strconv.FormatBool(value)}
	case int:
		return []string{strconv.Itoa(value)}
	case float64:
		return []string{strconv.FormatFloat(value, 'f', -1, 64)}
	case string:
		return []string{value}
	default:
		return []string{fmt.Sprint(value)}
	}
}

// offer puts a reading in a one-slot channel that only its sender fills, replacing a reading the
// receiver has not taken yet.
//
// Parameters:
//   - readings: the channel.
//   - reading: the newest reading.
func offer[T any](readings chan Reading[T], reading Reading[T]) {
	select {
	case readings <- reading:
		return
	default:
	}

	select {
	case <-readings:
	default:
	}

	readings <- reading
}
