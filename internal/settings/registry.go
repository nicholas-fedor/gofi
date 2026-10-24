// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"errors"
	"fmt"
	"slices"
)

// Kind is a setting's value type.
type Kind int

// Def defines one setting. A setting never holds a credential, since gofi config prints and
// exports the settings and the running gofi sends them to commands over its socket. Credentials
// live in the secrets store.
type Def struct {
	// Bounds, when set, is the range a number must lie in.
	Bounds *Bounds
	// Key is the dotted name, such as "audio.sample_rate".
	Key string
	// Doc is a one-line description.
	Doc string
	// Default is the canonical text of the default value.
	Default string
	// Choices, when set, lists the only accepted canonical values.
	Choices []string
	// Kind is the value type.
	Kind Kind
	// Restart reports whether a change takes effect only after gofi restarts.
	Restart bool
}

// Bounds is the range of a number setting, ends included.
type Bounds struct {
	// Min is the least value.
	Min float64
	// Max is the greatest value.
	Max float64
}

// Registry is an ordered set of setting definitions.
type Registry struct {
	byKey map[string]Def
	defs  []Def
}

// SearchLocalKey is the setting that keeps the music folders in a search of every source.
const SearchLocalKey = "search.local"

// TerminalKey is the terminal the tray icon and the widget open gofi in: empty, a terminal's
// desktop entry, or a command.
const TerminalKey = "desktop.terminal"

// textOn is the canonical text of a boolean setting that is on.
const textOn = "true"

// textOff is the canonical text of a boolean setting that is off.
const textOff = "false"

// textAuto is the value of a setting that leaves its choice to gofi.
const textAuto = "auto"

// pollMinutesMax is the longest wait between checks of a music folder gofi cannot watch: a day.
const pollMinutesMax = 24 * 60

// Setting kinds.
const (
	// KindInt is an integer.
	KindInt Kind = iota + 1
	// KindBool is true or false.
	KindBool
	// KindString is free text, or one of Choices when they are set.
	KindString
	// KindPaths is a list of absolute paths. "~" and relative paths are expanded when set.
	KindPaths
	// KindFloat is a decimal number, such as a gain in dB, within Bounds when they are set.
	KindFloat
)

var (
	// ErrUnknownKey is returned for a key that is not a setting.
	ErrUnknownKey = errors.New("unknown setting")
	// ErrInvalidValue is returned for a value the setting does not accept.
	ErrInvalidValue = errors.New("invalid value")
)

// Builtin returns gofi's settings, in the order gofi config list shows them.
//
// Returns:
//   - *Registry: the registry of every setting.
func Builtin() *Registry {
	return NewRegistry(
		slices.Concat(
			audioDefs(), libraryDefs(), interfaceDefs(), desktopDefs(), scrobbleDefs(), radioDefs(), podcastDefs(),
		),
	)
}

// libraryDefs returns the settings of the music folders and search. The running gofi watches
// the folders for changes by default, and checks a folder it cannot watch, such as one on a
// network share, every quarter of an hour.
//
// Returns:
//   - []Def: the settings, in list order.
func libraryDefs() []Def {
	return []Def{
		{
			Key:     "library.paths",
			Doc:     "Folders scanned for music",
			Kind:    KindPaths,
			Default: "[]",
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "library.watch",
			Doc:     "Whether the running gofi watches the music folders for changes",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "library.poll_minutes",
			Doc:     "Minutes between checks of a music folder gofi cannot watch, such as on a share, from 1 to 1440",
			Kind:    KindInt,
			Default: "15",
			Choices: nil,
			Bounds:  &Bounds{Min: 1, Max: pollMinutesMax},
			Restart: false,
		},
		{
			Key:     SearchLocalKey,
			Doc:     "Whether a search of every source includes the music folders",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
	}
}

// interfaceDefs returns the settings of the TUI.
//
// Returns:
//   - []Def: the settings, in list order.
func interfaceDefs() []Def {
	return []Def{
		{
			Key:     "ui.theme",
			Doc:     "Theme family, such as gofi or catppuccin, or a single theme",
			Kind:    KindString,
			Default: "gofi",
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "ui.appearance",
			Doc:     "Dark or light variant, or auto to follow the terminal",
			Kind:    KindString,
			Default: textAuto,
			Choices: []string{textAuto, "dark", "light"},
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "ui.mouse",
			Doc:     "Whether gofi takes the mouse, or leaves it to the terminal's own selection",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: true,
		},
		{
			Key:     "ui.cover_art",
			Doc:     "How covers draw: auto picks kitty graphics or sixel where the terminal has them, else blocks",
			Kind:    KindString,
			Default: textAuto,
			Choices: []string{textAuto, "kitty", "sixel", "blocks"},
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "ui.first_run",
			Doc:     "Whether the first run shows while gofi has no music folders and no servers",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: true,
		},
	}
}

// desktopDefs returns the settings of the desktop integrations and the secrets store.
//
// Returns:
//   - []Def: the settings, in list order.
func desktopDefs() []Def {
	return slices.Concat([]Def{
		{
			Key:     "notifications.enabled",
			Doc:     "Whether a desktop notification shows when the track changes",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
	}, serviceDefs(), []Def{
		{
			Key:     "secrets.backend",
			Doc:     "Where credentials live: the OS keyring, or an encrypted file (set with gofi auth init)",
			Kind:    KindString,
			Default: "keyring",
			Choices: []string{"keyring", "file"},
			Bounds:  nil,
			Restart: true,
		},
	})
}

// serviceDefs returns the settings of gofi serve: its tray icon, its start at login, what q
// does in its TUI, whether its TUI opens as it was left, and the terminal its tray icon opens.
//
// Returns:
//   - []Def: the settings, in list order.
func serviceDefs() []Def {
	return []Def{
		{
			Key:     "desktop.tray",
			Doc:     "Whether gofi shows an icon with the player's controls in the system tray",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "desktop.autostart",
			Doc:     "Whether gofi starts in the background when you log in, as its systemd user service",
			Kind:    KindBool,
			Default: textOff,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "ui.q",
			Doc:     "What q does in the TUI: close it and keep gofi playing, or quit gofi",
			Kind:    KindString,
			Default: "close",
			Choices: []string{"close", "quit"},
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "ui.resume",
			Doc:     "Whether the TUI of gofi serve opens as it was left, rather than afresh",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key: TerminalKey,
			Doc: "The terminal the tray icon and the widget open gofi in: empty for your default, " +
				"a terminal's desktop entry such as kitty.desktop, or a command such as konsole -e",
			Kind:    KindString,
			Default: "",
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
	}
}

// scrobbleDefs returns the settings of play reporting. ListenBrainz and Last.fm start on, but
// report nothing until gofi scrobble links them. The servers report the plays of their own
// tracks from the start, as other players of those servers do.
//
// Returns:
//   - []Def: the settings, in list order.
func scrobbleDefs() []Def {
	return []Def{
		{
			Key:     "scrobble.listenbrainz",
			Doc:     "Whether plays go to ListenBrainz once linked (with gofi scrobble listenbrainz login)",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "scrobble.lastfm",
			Doc:     "Whether plays go to Last.fm once linked (with gofi scrobble lastfm login)",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     "scrobble.servers",
			Doc:     "Whether music servers hear of the plays of their own tracks",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
	}
}

// NewRegistry returns a registry of defs, in the given order.
func NewRegistry(defs []Def) *Registry {
	r := &Registry{byKey: make(map[string]Def, len(defs)), defs: slices.Clone(defs)}
	for _, d := range defs {
		r.byKey[d.Key] = d
	}

	return r
}

// Defs returns the definitions in order.
func (r *Registry) Defs() []Def {
	return slices.Clone(r.defs)
}

// Lookup returns the definition of key.
func (r *Registry) Lookup(key string) (Def, error) {
	d, ok := r.byKey[key]
	if !ok {
		return Def{}, fmt.Errorf("%w: %q", ErrUnknownKey, key)
	}

	return d, nil
}
