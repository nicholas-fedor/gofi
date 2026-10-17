// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// toastKind is how serious a toast is. It sets the toast's mark, its color and how long it
// shows.
type toastKind int

// toast is one notification in the stack.
type toast struct {
	// expires is when the toast leaves the stack, or the zero time for a toast that stays until
	// it is dismissed or replaced.
	expires time.Time
	// title follows the mark in the top border.
	title string
	// body is the line inside the box.
	body string
	// kind is how serious the toast is.
	kind toastKind
}

// toastState is the stack of toasts drawn over the main panel. It holds the toasts oldest
// first, so the newest one sits at the bottom of the stack. Its zero value is an empty stack.
type toastState struct {
	// shown holds the toasts on screen, oldest first.
	shown []toast
}

// toastTickMsg is sent when the time of a timed toast is up.
type toastTickMsg struct {
	// at is when the timer fired.
	at time.Time
}

// The kinds of toast, from the toast component board.
const (
	// toastInfo reports something that needs no action. It leaves after infoTimeout.
	toastInfo toastKind = iota + 1
	// toastWarning reports something the user may want to act on. It leaves after
	// warningTimeout.
	toastWarning
	// toastError reports a failure. It stays until it is dismissed or replaced.
	toastError
)

// Toast stacking and timing.
const (
	// maxToasts is the most toasts the stack holds, as the notifications board shows.
	maxToasts = 3
	// infoTimeout is how long an info toast shows.
	infoTimeout = 4 * time.Second
	// warningTimeout is how long a warning toast shows, twice an info toast, since a warning
	// asks the user to act.
	warningTimeout = 8 * time.Second
	// glyphInfo marks an info toast.
	glyphInfo = "i"
)

// dismiss takes one toast off the stack.
//
// Parameters:
//   - index: the toast's place in the stack, oldest first. A place the stack does not hold
//     changes nothing.
func (s *toastState) dismiss(index int) {
	if index < 0 || index >= len(s.shown) {
		return
	}

	s.shown = slices.Delete(slices.Clone(s.shown), index, index+1)
}

// evictee returns the toast an overfull stack drops: the oldest timed toast before the newest
// one, or the oldest toast when every toast before the newest is an error.
//
// Returns:
//   - int: the index of the toast to drop.
func (s *toastState) evictee() int {
	older := s.shown[:len(s.shown)-1]

	timed := slices.IndexFunc(older, func(shown toast) bool { return !shown.expires.IsZero() })
	if timed < 0 {
		return 0
	}

	return timed
}

// key clears the stack on esc while any toast shows, as esc clears in the keymap. Every other
// key, and esc over an empty stack, is left for the rest of the TUI.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the key dismissed the toasts.
func (s *toastState) key(key string) bool {
	if len(s.shown) == 0 || key != keymap.Esc {
		return false
	}

	s.shown = nil

	return true
}

// push shows a toast at the bottom of the stack. A toast with the same kind and title replaces
// the one shown, taking its new body and a new timeout, so a repeated failure shows once. When
// the stack is full, the oldest timed toast leaves, so an error stays until it is dismissed or
// replaced. Only a stack of errors drops its oldest error.
//
// Parameters:
//   - kind: how serious the toast is.
//   - title: the title in the top border.
//   - body: the line inside the box.
//
// Returns:
//   - tea.Cmd: the timer that delivers a toastTickMsg once the toast's time is up, or nil for
//     an error toast, which has no timeout.
func (s *toastState) push(kind toastKind, title, body string) tea.Cmd {
	timeout := kind.timeout()
	// The deadline is taken before the timer starts, so the timer never fires before it.
	now := time.Now()
	next := toast{expires: time.Time{}, title: title, body: body, kind: kind}

	if timeout > 0 {
		next.expires = now.Add(timeout)
	}

	s.shown = slices.DeleteFunc(s.shown, func(shown toast) bool {
		return shown.kind == kind && shown.title == title
	})
	s.shown = append(s.shown, next)

	if len(s.shown) > maxToasts {
		drop := s.evictee()

		s.shown = slices.Delete(s.shown, drop, drop+1)
	}

	if timeout == 0 {
		return nil
	}

	return tea.Tick(timeout, func(at time.Time) tea.Msg { return toastTickMsg{at: at} })
}

// tick removes the timed toasts whose time is up. A toast that was pushed again since the timer
// started has a later deadline, so it stays until its own timer fires.
//
// Parameters:
//   - msg: the timer's message.
func (s *toastState) tick(msg toastTickMsg) {
	s.shown = slices.DeleteFunc(s.shown, func(shown toast) bool {
		return !shown.expires.IsZero() && !msg.at.Before(shown.expires)
	})
}

// look returns how a kind of toast shows: a cross in the error color, a triangle in the warning
// color, or an i in the accent color.
//
// Returns:
//   - string: the mark before the title.
//   - theme.Token: the color of the mark and the border.
func (k toastKind) look() (string, theme.Token) {
	switch k {
	case toastError:
		return style.GlyphFailed, theme.Error
	case toastWarning:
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
func (k toastKind) timeout() time.Duration {
	switch k {
	case toastError:
		return 0
	case toastWarning:
		return warningTimeout
	default:
		// Info, and any kind not named, leaves as soon as an info toast does.
		return infoTimeout
	}
}
