// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/refusal"
)

// kind is a setting's value type.
type kind int

// Def defines one setting. A setting's value is never a credential, which belongs in the secrets
// store, since gofi config prints and exports the settings and the running gofi sends them to
// commands over its socket.
type Def struct {
	// Bounds, when set, is the range a number must lie in.
	Bounds *bounds
	// Key is the dotted name, such as "audio.sample_rate".
	Key string
	// Doc is a one-line description.
	Doc string
	// Default is the canonical text of the default value.
	Default string
	// Choices, when set, lists the only accepted canonical values.
	Choices []string
	// Kind is the value type.
	Kind kind
	// Restart reports whether a change takes effect only after gofi restarts.
	Restart bool
}

// bounds is the range of a number setting, ends included.
type bounds struct {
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

// textAuto is the value of a setting that leaves its choice to gofi.
const textAuto = "auto"

// pollMinutesMax is the longest wait between checks of a music folder gofi cannot watch, a day.
const pollMinutesMax = 24 * 60

// Setting kinds.
const (
	// kindInt is an integer.
	kindInt kind = iota + 1
	// kindBool is true or false.
	kindBool
	// kindString is free text, or one of Choices when they are set.
	kindString
	// kindPaths is a list of absolute paths.
	//
	// "~" and relative paths are expanded when set.
	kindPaths
	// kindFloat is a decimal number, such as a gain in dB, within Bounds when they are set.
	kindFloat
)

var (
	// ErrUnknownKey is returned for a key that is not a setting, which is the caller's mistake.
	ErrUnknownKey = refusal.New("unknown setting")
	// ErrInvalidValue is returned for a value the setting does not accept, which is the caller's
	// mistake.
	ErrInvalidValue = refusal.New("invalid value")
)

// Builtin returns gofi's settings, in the order "gofi config list" shows them.
//
// Returns:
//   - *Registry: the registry of every setting.
func Builtin() *Registry {
	return newRegistry(
		slices.Concat(
			audioDefs(), equalizerDefs(), localDefs(), interfaceDefs(), desktopDefs(), scrobbleDefs(), radioDefs(),
			podcastDefs(),
		),
	)
}

// localDefs returns the settings of the music folders and search. The running gofi watches the
// folders for changes by default. It checks a folder it cannot watch, such as one on a network
// share, every quarter of an hour.
//
// Returns:
//   - []Def: the settings, in list order.
func localDefs() []Def {
	return []Def{
		{
			Key:     LocalPathsKey,
			Doc:     "Folders scanned for music",
			Kind:    kindPaths,
			Default: "[]",
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     LocalWatchKey,
			Doc:     "Whether the running gofi watches the music folders for changes",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     LocalPollKey,
			Doc:     "Minutes between checks of a music folder gofi cannot watch, such as on a share, from 1 to 1440",
			Kind:    kindInt,
			Default: "15",
			Choices: nil,
			Bounds:  &bounds{Min: 1, Max: pollMinutesMax},
			Restart: false,
		},
		{
			Key:     SearchLocalKey,
			Doc:     "Whether a search of every source includes the music folders",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     LibraryArticlesKey,
			Doc:     "Leading words names without a sort tag sort without, apart by spaces, or empty for none",
			Kind:    kindString,
			Default: catalog.DefaultArticles().String(),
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
			Key:     ThemeKey,
			Doc:     "Theme family, such as gofi or catppuccin, or a single theme",
			Kind:    kindString,
			Default: "gofi",
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     AppearanceKey,
			Doc:     "Dark or light variant, or auto to follow the terminal",
			Kind:    kindString,
			Default: textAuto,
			Choices: []string{textAuto, "dark", "light"},
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     MouseKey,
			Doc:     "Whether gofi takes the mouse, or leaves it to the terminal's own selection",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: true,
		},
		{
			Key:     CoverArtKey,
			Doc:     "How covers draw, with the terminal's best method for auto",
			Kind:    kindString,
			Default: textAuto,
			Choices: []string{textAuto, "kitty", "sixel", "blocks"},
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     MotionKey,
			Doc:     "Whether the TUI animates, such as toasts sliding in",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     FirstRunKey,
			Doc:     "Whether the first run shows while gofi has no music folders and no servers",
			Kind:    kindBool,
			Default: TextTrue,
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
			Key:     NotificationsKey,
			Doc:     "Whether a desktop notification shows when the track changes",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
	}, serviceDefs(), []Def{
		{
			Key:     SecretsBackendKey,
			Doc:     "Where credentials live: the OS keyring, or an encrypted file (set with gofi auth init)",
			Kind:    kindString,
			Default: "keyring",
			Choices: []string{"keyring", "file"},
			Bounds:  nil,
			Restart: true,
		},
	})
}

// serviceDefs returns the settings of gofi serve:
//   - its tray icon.
//   - its start at login.
//   - what q does in its TUI.
//   - whether its TUI opens as it was left.
//   - the terminal its tray icon opens.
//
// Returns:
//   - []Def: the settings, in list order.
func serviceDefs() []Def {
	return []Def{
		{
			Key:     TrayKey,
			Doc:     "Whether gofi shows an icon with the player's controls in the system tray",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     AutostartKey,
			Doc:     "Whether gofi starts in the background when you log in, as its systemd user service",
			Kind:    kindBool,
			Default: TextFalse,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     QActionKey,
			Doc:     "What q does in the TUI: close it and keep gofi playing, or quit gofi",
			Kind:    kindString,
			Default: qCloses,
			Choices: []string{qCloses, quitsServe},
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     ResumeKey,
			Doc:     "Whether the TUI of gofi serve opens as it was left, rather than afresh",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key: TerminalKey,
			Doc: "The terminal the tray icon and the widget open gofi in: empty for your default, " +
				"a terminal's desktop entry such as kitty.desktop, or a command such as konsole -e",
			Kind:    kindString,
			Default: "",
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
	}
}

// scrobbleDefs returns the settings of play reporting. ListenBrainz and Last.fm start on, but
// report nothing until gofi scrobble links them. The servers report the plays of their own tracks
// from the start.
//
// Returns:
//   - []Def: the settings, in list order.
func scrobbleDefs() []Def {
	return []Def{
		{
			Key:     ListenBrainzKey,
			Doc:     "Whether plays go to ListenBrainz once linked (with gofi scrobble listenbrainz login)",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     LastfmKey,
			Doc:     "Whether plays go to Last.fm once linked (with gofi scrobble lastfm login)",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
		{
			Key:     ScrobbleServersKey,
			Doc:     "Whether music servers hear of the plays of their own tracks",
			Kind:    kindBool,
			Default: TextTrue,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
	}
}

// newRegistry returns a registry of the definitions, in the order they are passed.
//
// Parameters:
//   - defs: the definitions, each with a key of its own.
//
// Returns:
//   - *Registry: the registry.
func newRegistry(defs []Def) *Registry {
	r := &Registry{byKey: make(map[string]Def, len(defs)), defs: slices.Clone(defs)}
	for _, d := range defs {
		r.byKey[d.Key] = d
	}

	return r
}

// Defs returns the definitions in order.
//
// Returns:
//   - []Def: a copy of the definitions.
func (r *Registry) Defs() []Def {
	return slices.Clone(r.defs)
}

// Lookup returns the definition of key.
//
// Parameters:
//   - key: the setting's key.
//
// Returns:
//   - Def: the definition.
//   - error: [ErrUnknownKey].
func (r *Registry) Lookup(key string) (Def, error) {
	d, ok := r.byKey[key]
	if !ok {
		return Def{}, fmt.Errorf("%w: %q", ErrUnknownKey, key)
	}

	return d, nil
}
