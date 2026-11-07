// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Kind is how serious a toast is. It sets the toast's mark, its color and how long it shows.
type Kind int

// Item is one notification in the stack.
type Item struct {
	// Expires is when the toast leaves the stack, or the zero time for a toast that stays until
	// it is dismissed or replaced.
	Expires time.Time
	// Title follows the mark in the top border.
	Title string
	// Body is the line inside the box.
	Body string
	// Kind is how serious the toast is.
	Kind Kind
}

// Stack is the stack of toasts drawn over the main panel. It holds the toasts oldest first, so
// the newest one sits at the bottom of the stack. Its zero value is an empty stack. A Stack
// holds no lock, so only the update loop may use it.
type Stack struct {
	// shown holds the toasts on screen, oldest first.
	shown []Item
}

// The kinds of toast, from the toast component board.
const (
	// Info reports something that needs no action. It leaves after 4 seconds.
	Info Kind = iota + 1
	// Warning reports something the user may want to act on. It leaves after 8 seconds.
	Warning
	// Error reports a failure. It stays until it is dismissed or replaced.
	Error
)

// glyphInfo marks an info toast.
const glyphInfo = "i"

// Dismiss takes one toast off the stack.
//
// Parameters:
//   - index: the toast's place in the stack, oldest first. A place the stack does not hold
//     changes nothing.
func (s *Stack) Dismiss(index int) {
	if index < 0 || index >= len(s.shown) {
		return
	}

	s.shown = slices.Delete(slices.Clone(s.shown), index, index+1)
}

// Key clears the stack on esc while any toast shows, as esc clears in the keymap. Every other
// key, and esc over an empty stack, is left for the rest of the TUI.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the key dismissed the toasts.
func (s *Stack) Key(key string) bool {
	if len(s.shown) == 0 || key != keymap.Esc {
		return false
	}

	s.shown = nil

	return true
}

// Shown returns the toasts on screen, oldest first.
//
// Returns:
//   - []Item: a copy of the toasts, or nil for an empty stack.
func (s *Stack) Shown() []Item {
	return slices.Clone(s.shown)
}

// look returns how a kind of toast shows: a cross in the error color, a triangle in the warning
// color, or an i in the accent color.
//
// Returns:
//   - string: the mark before the title.
//   - theme.Token: the color of the mark and the border.
func (k Kind) look() (string, theme.Token) {
	switch k {
	case Error:
		return style.GlyphFailed, theme.Error
	case Warning:
		return style.GlyphSignIn, theme.Warning
	default:
		// Info, and any kind not named, takes the info look.
		return glyphInfo, theme.Accent
	}
}

// timeout returns how long a kind of toast shows.
//
// Returns:
//   - [time.Duration]: the timeout, or 0 for an error toast, which stays until it is dismissed or
//     replaced.
func (k Kind) timeout() time.Duration {
	switch k {
	case Error:
		return 0
	case Warning:
		return warningTimeout
	default:
		// Info, and any kind not named, leaves as soon as an info toast does.
		return infoTimeout
	}
}
