// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// item is one notification in the stack.
type item struct {
	// Shown is when the toast started to slide in.
	Shown time.Time
	// Expires is when the toast starts to slide out, or the zero time for a toast that stays
	// until it is dismissed or replaced.
	Expires time.Time
	// Title follows the mark in the top border.
	Title string
	// Body is the line inside the box.
	Body string
	// Failure is the text of the failure the toast reports, as the log has it, or "".
	Failure string
	// Kind is how serious the toast is.
	Kind ask.Kind
}

// Stack is the stack of toasts drawn over the main panel. Its toasts are in order, oldest first,
// and the newest one is drawn at the bottom of the stack. Its zero value is an empty stack whose
// toasts show and leave at once. A Stack holds no lock, so only the update loop may use it.
type Stack struct {
	// motion is the clock the toasts slide on, or nil to show them at once.
	motion *motion.Motion
	// shown holds the toasts on screen, oldest first.
	shown []item
}

// glyphInfo marks an info toast.
const glyphInfo = "i"

// New returns an empty stack whose toasts slide in and out on the clock of the TUI's animations.
//
// Parameters:
//   - clock: the clock of the TUI's animations.
//
// Returns:
//   - *Stack: the stack.
func New(clock *motion.Motion) *Stack {
	return &Stack{motion: clock, shown: nil}
}

// Dismiss takes one toast off the stack.
//
// Parameters:
//   - index: the toast's place in the stack, oldest first. A place outside the stack changes
//     nothing.
func (s *Stack) Dismiss(index int) {
	if index < 0 || index >= len(s.shown) {
		return
	}

	s.shown = slices.Delete(slices.Clone(s.shown), index, index+1)
}

// Failure returns the failure a toast reports, for the log to show its entry.
//
// Parameters:
//   - index: the toast's place in the stack, oldest first.
//
// Returns:
//   - string: the failure's text, as the log has it.
//   - bool: whether the toast at that place reports a failure.
func (s *Stack) Failure(index int) (string, bool) {
	if index < 0 || index >= len(s.shown) || s.shown[index].Failure == "" {
		return "", false
	}

	return s.shown[index].Failure, true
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

// TakeFailure takes the newest toast that reports a failure off the stack, as the log key does
// when it shows the failure's entry.
//
// Returns:
//   - string: the failure's text, as the log has it, or "" while no toast reports one.
func (s *Stack) TakeFailure() string {
	for i, shown := range slices.Backward(s.shown) {
		if shown.Failure != "" {
			s.Dismiss(i)

			return shown.Failure
		}
	}

	return ""
}

// lookOf returns how a kind of toast shows: a cross in the error color, a triangle in the warning
// color, or an "i" in the accent color.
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
