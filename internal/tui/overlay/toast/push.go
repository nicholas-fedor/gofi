// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TickMsg is sent when the time of a timed toast is up.
type TickMsg struct {
	// At is when the timer fired.
	At time.Time
}

// Toast stacking and timing.
const (
	// maxToasts is the most toasts in the stack at once, as the notifications board shows.
	maxToasts = 3
	// infoTimeout is how long an info toast shows.
	infoTimeout = 4 * time.Second
	// warningTimeout is how long a warning toast shows. It is twice an info toast's time, since
	// the user has to act on a warning.
	warningTimeout = 8 * time.Second
)

// Push shows a toast at the bottom of the stack. A toast with the same kind and title replaces
// the one shown with its new body and a new timeout, which makes a repeated failure show once.
// When the stack of 3 is full, the oldest timed toast leaves. An error without a timer is shown
// until the user dismisses it or a push replaces it. Only a stack of such errors drops its oldest
// error.
//
// Parameters:
//   - kind: how serious the toast is.
//   - title: the title in the top border.
//   - body: the line inside the box.
//
// Returns:
//   - tea.Cmd: the timer that delivers a TickMsg once the toast's time is up, or nil for an
//     error toast, which has no timeout.
func (s *Stack) Push(kind ask.Kind, title, body string) tea.Cmd {
	return s.show(kind, title, body, timeoutOf(kind))
}

// Tick removes the timed toasts whose time is up. A toast that was pushed again since the timer
// started has a later deadline, so it stays until its own timer fires.
//
// Parameters:
//   - msg: the timer's message.
func (s *Stack) Tick(msg TickMsg) {
	s.shown = slices.DeleteFunc(s.shown, func(shown item) bool {
		return !shown.Expires.IsZero() && !msg.At.Before(shown.Expires)
	})
}

// show shows a toast at the bottom of the stack, as Push describes, for a timeout of the
// caller's choosing.
//
// Parameters:
//   - kind: how serious the toast is.
//   - title: the title in the top border.
//   - body: the line inside the box.
//   - timeout: how long the toast shows, or 0 for a toast that stays until it is dismissed or
//     replaced.
//
// Returns:
//   - tea.Cmd: the timer that delivers a TickMsg once the toast's time is up, or nil without a
//     timeout.
func (s *Stack) show(kind ask.Kind, title, body string, timeout time.Duration) tea.Cmd {
	// The deadline is taken before the timer starts. The timer then never fires before the deadline.
	now := time.Now()
	next := item{Expires: time.Time{}, Title: title, Body: body, Kind: kind}

	if timeout > 0 {
		next.Expires = now.Add(timeout)
	}

	s.shown = slices.DeleteFunc(s.shown, func(shown item) bool {
		return shown.Kind == kind && shown.Title == title
	})
	s.shown = append(s.shown, next)

	if len(s.shown) > maxToasts {
		drop := s.evictee()

		s.shown = slices.Delete(s.shown, drop, drop+1)
	}

	if timeout == 0 {
		return nil
	}

	return tea.Tick(timeout, func(at time.Time) tea.Msg { return TickMsg{At: at} })
}

// evictee returns the toast an overfull stack drops: the oldest timed toast before the newest
// one, or the oldest toast when every toast before the newest is an error without a timer.
//
// Returns:
//   - int: the index of the toast to drop.
func (s *Stack) evictee() int {
	older := s.shown[:len(s.shown)-1]

	timed := slices.IndexFunc(older, func(shown item) bool { return !shown.Expires.IsZero() })
	if timed < 0 {
		return 0
	}

	return timed
}
