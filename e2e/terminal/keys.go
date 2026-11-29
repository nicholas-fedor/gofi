// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// The keys that open each view, in the order of the sidebar and the tab strip.
const (
	// ViewArtists opens the Artists view.
	ViewArtists = "1"
	// ViewAlbums opens the Albums view.
	ViewAlbums = "2"
	// ViewTracks opens the Tracks view.
	ViewTracks = "3"
	// ViewPlaylists opens the Playlists view.
	ViewPlaylists = "4"
	// ViewQueue opens the Queue view.
	ViewQueue = "5"
	// ViewRadio opens the Radio view.
	ViewRadio = "6"
	// ViewSources opens the Sources view.
	ViewSources = "7"
)

// errUnknownKey is returned by [Term.Press] for a key name it cannot send.
var errUnknownKey = errors.New("unknown key")

// keySequence returns the bytes an xterm sends for a key, named as bubbletea names key presses:
//   - a single character, such as q, / or ?.
//   - a named key, such as enter, esc, tab, space, backspace, up, pgdown or home.
//   - shift+ an arrow or tab.
//   - ctrl+ a letter.
//
// Parameters:
//   - name: the key name.
//
// Returns:
//   - string: the bytes to write to the terminal.
//   - error: a failure for a key name it cannot send.
func keySequence(name string) (string, error) {
	if utf8.RuneCountInString(name) == 1 {
		return name, nil
	}

	seq, ok := namedKeys()[name]
	if ok {
		return seq, nil
	}

	letter, ok := strings.CutPrefix(name, "ctrl+")
	if ok && len(letter) == 1 && letter[0] >= 'a' && letter[0] <= 'z' {
		return string(rune(letter[0] - 'a' + 1)), nil
	}

	return "", fmt.Errorf("%w: %q", errUnknownKey, name)
}

// namedKeys returns the xterm sequences of the keys with names.
//
// Returns:
//   - map[string]string: the sequence of each key name.
func namedKeys() map[string]string {
	return map[string]string{
		"enter":       "\r",
		"esc":         "\x1b",
		"tab":         "\t",
		"shift+tab":   "\x1b[Z",
		"space":       " ",
		"backspace":   "\x7f",
		"delete":      "\x1b[3~",
		"up":          "\x1b[A",
		"down":        "\x1b[B",
		"right":       "\x1b[C",
		"left":        "\x1b[D",
		"shift+up":    "\x1b[1;2A",
		"shift+down":  "\x1b[1;2B",
		"shift+right": "\x1b[1;2C",
		"shift+left":  "\x1b[1;2D",
		"home":        "\x1b[H",
		"end":         "\x1b[F",
		"pgup":        "\x1b[5~",
		"pgdown":      "\x1b[6~",
	}
}
