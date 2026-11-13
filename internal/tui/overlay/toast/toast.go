// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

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
	Kind ask.Kind
}

// Stack is the stack of toasts drawn over the main panel. It holds the toasts oldest first, so
// the newest one sits at the bottom of the stack. Its zero value is an empty stack. A Stack
// holds no lock, so only the update loop may use it.
type Stack struct {
	// shown holds the toasts on screen, oldest first.
	shown []Item
}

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

// lookOf returns how a kind of toast shows: a cross in the error color, a triangle in the warning
// color, or an i in the accent color.
//
// Parameters:
//   - kind: the kind of toast.
//
// Returns:
//   - string: the mark before the title.
//   - theme.Token: the color of the mark and the border.
func lookOf(kind ask.Kind) (string, theme.Token) {
	switch kind {
	case ask.Error:
		return style.GlyphFailed, theme.Error
	case ask.Warning:
		return style.GlyphSignIn, theme.Warning
	default:
		// Info, and any kind not named, takes the info look.
		return glyphInfo, theme.Accent
	}
}

// timeoutOf returns how long a kind of toast shows.
//
// Parameters:
//   - kind: the kind of toast.
//
// Returns:
//   - [time.Duration]: the timeout, or 0 for an error toast, which stays until it is dismissed or
//     replaced.
func timeoutOf(kind ask.Kind) time.Duration {
	switch kind {
	case ask.Error:
		return 0
	case ask.Warning:
		return warningTimeout
	default:
		// Info, and any kind not named, leaves as soon as an info toast does.
		return infoTimeout
	}
}
