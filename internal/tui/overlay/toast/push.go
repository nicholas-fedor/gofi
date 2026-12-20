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
	// slideSpan is how long a toast takes to slide in, and to slide out.
	slideSpan = 200 * time.Millisecond
)

// Push slides a toast in at the bottom of the stack. A toast with the same kind and title
// replaces the one shown with its new body and a new timeout, which makes a repeated failure show
// once. It shows at once where the one it replaces was fully in.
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
//   - tea.Cmd: the timer that delivers a TickMsg once the toast's time is up, with the frames of
//     its slide. An error toast has no timeout.
func (s *Stack) Push(kind ask.Kind, title, body string) tea.Cmd {
	return s.show(newItem(kind, title, body, nil), timeoutOf(kind))
}

// Report pushes a toast a part of the TUI asked for, as Push does. A toast with a failure keeps
// it, for the log key and a click on the toast to show the failure's entry.
//
// Parameters:
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: the timer and the frames of the slide, as Push returns them.
func (s *Stack) Report(msg *ask.ToastMsg) tea.Cmd {
	return s.show(newItem(msg.Kind, msg.Title, msg.Body, msg.Err), timeoutOf(msg.Kind))
}

// Tick slides out the timed toasts whose time is up, and removes those that have slid out. A
// toast that was pushed again since the timer started has a later deadline, so it stays until its
// own timer fires.
//
// Parameters:
//   - msg: the timer's message.
//
// Returns:
//   - tea.Cmd: the frames of the slide and the timer that removes the toasts once they are out,
//     or nil while no toast slides out.
func (s *Stack) Tick(msg TickMsg) tea.Cmd {
	slide := s.motion.Span(slideSpan)
	leaving := false

	s.shown = slices.DeleteFunc(s.shown, func(shown item) bool {
		if shown.Expires.IsZero() || msg.At.Before(shown.Expires) {
			return false
		}

		if msg.At.Before(shown.Expires.Add(slide)) {
			leaving = true

			return false
		}

		return true
	})

	if !leaving {
		return nil
	}

	return tea.Batch(s.motion.Animate(slide), tick(slide))
}

// show shows a toast at the bottom of the stack, as Push describes, for a timeout of the
// caller's choosing.
//
// Parameters:
//   - toast: the toast's kind, title, body and failure. Its times are set here.
//   - timeout: how long the toast shows, or 0 for a toast that stays until it is dismissed or
//     replaced.
//
// Returns:
//   - tea.Cmd: the timer that delivers a TickMsg once the toast's time is up, with the frames of
//     its slide.
func (s *Stack) show(toast *item, timeout time.Duration) tea.Cmd {
	// The deadline is taken before the timer starts. The timer then never fires before the deadline.
	now := s.motion.Now()
	next, kind, title := *toast, toast.Kind, toast.Title

	next.Shown, next.Expires = now, time.Time{}

	if timeout > 0 {
		next.Expires = now.Add(timeout)
	}

	// A toast that replaces one in its place shows at once rather than slide in again.
	at := slices.IndexFunc(s.shown, func(shown item) bool { return shown.Kind == kind && shown.Title == title })
	if at >= 0 {
		if s.away(&s.shown[at]) == 0 {
			next.Shown = s.shown[at].Shown
		}

		s.shown = slices.Delete(s.shown, at, at+1)
	}

	s.shown = append(s.shown, next)

	if len(s.shown) > maxToasts {
		drop := s.evictee()

		s.shown = slices.Delete(s.shown, drop, drop+1)
	}

	slide := s.motion.Animate(slideSpan)
	if timeout == 0 {
		return slide
	}

	return tea.Batch(slide, tick(timeout))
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

// newItem returns a toast whose times show sets.
//
// Parameters:
//   - kind: how serious the toast is.
//   - title: the title in the top border.
//   - body: the line inside the box.
//   - failure: the failure the toast reports, or nil.
//
// Returns:
//   - *item: the toast, with the failure's text as the log has it.
func newItem(kind ask.Kind, title, body string, failure error) *item {
	shown := &item{Shown: time.Time{}, Expires: time.Time{}, Title: title, Body: body, Failure: "", Kind: kind}
	if failure != nil {
		shown.Failure = failure.Error()
	}

	return shown
}

// tick returns the timer that delivers a [TickMsg] after a wait.
//
// Parameters:
//   - wait: how long the timer waits.
//
// Returns:
//   - tea.Cmd: the timer.
func tick(wait time.Duration) tea.Cmd {
	return tea.Tick(wait, func(at time.Time) tea.Msg { return TickMsg{At: at} })
}
