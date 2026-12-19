// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package motion

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// FrameMsg is a frame of the TUI's animations.
type FrameMsg struct{}

// SettingMsg reports ui.motion after a change of the settings.
type SettingMsg struct {
	// On reports whether the TUI animates.
	On bool
}

// Motion is the clock the TUI's animations measure from, and the source of their frames.
//
// A nil Motion does not animate and tells the time with [time.Now]. It holds no lock, so only
// the update loop may use it.
type Motion struct {
	// now tells the time.
	now func() time.Time
	// until is when the last animation started ends.
	until time.Time
	// on reports whether the TUI animates.
	on bool
	// blurred reports whether the terminal has lost focus.
	blurred bool
	// waiting reports whether a frame is pending.
	waiting bool
}

// Frame intervals.
const (
	// focusedFrame is the time between frames while the terminal has focus: 60 a second.
	focusedFrame = time.Second / 60
	// blurredFrame is the time between frames while the terminal has lost focus: 20 a second.
	blurredFrame = time.Second / 20
)

// New returns the clock of a TUI's animations, with the terminal focused.
//
// Parameters:
//   - now: tells the time, such as [time.Now].
//   - on: whether the TUI animates, from ui.motion.
//
// Returns:
//   - *Motion: the clock.
func New(now func() time.Time, on bool) *Motion {
	return &Motion{now: now, until: time.Time{}, on: on, blurred: false, waiting: false}
}

// Animate starts an animation that runs for a span from now. The frames come until the last
// animation started ends.
//
// Parameters:
//   - span: how long the animation runs.
//
// Returns:
//   - tea.Cmd: the command that delivers the next [FrameMsg], or nil while one is pending or the
//     TUI does not animate.
func (m *Motion) Animate(span time.Duration) tea.Cmd {
	if m == nil || !m.on {
		return nil
	}

	if end := m.now().Add(span); end.After(m.until) {
		m.until = end
	}

	return m.next()
}

// Msg takes the messages the clock follows:
//   - a [FrameMsg] asks for the next frame while an animation runs.
//   - a [SettingMsg] turns the animations on or off. Off, every animation is at its end and no
//     more frames come.
//   - [tea.FocusMsg] and [tea.BlurMsg] tell whether the terminal has focus. While it has none, the
//     frames come at 20 a second rather than 60. The clock leaves these to the other parts, which
//     follow the focus too.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command that delivers the next [FrameMsg], or nil.
//   - bool: whether the clock took the message, which it does for a frame and the setting.
func (m *Motion) Msg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case FrameMsg:
		return m.frame(), true
	case SettingMsg:
		m.on = msg.On

		return nil, true
	case tea.FocusMsg:
		m.blurred = false

		return nil, false
	case tea.BlurMsg:
		m.blurred = true

		return nil, false
	default:
		return nil, false
	}
}

// Now returns the time on the clock the animations measure from.
//
// Returns:
//   - [time.Time]: the time.
func (m *Motion) Now() time.Time {
	if m == nil {
		return time.Now()
	}

	return m.now()
}

// Progress returns how far an animation has come, from 0 as it starts to 1 at its end. While the
// TUI does not animate, every animation is at its end.
//
// Parameters:
//   - start: when the animation started.
//   - span: how long it runs.
//
// Returns:
//   - float64: the share of the span that has passed, from 0 to 1.
func (m *Motion) Progress(start time.Time, span time.Duration) float64 {
	if m == nil || !m.on || span <= 0 {
		return 1
	}

	return min(max(float64(m.now().Sub(start))/float64(span), 0), 1)
}

// Reset forgets the pending frame and the focus, for a TUI that opens on another terminal.
func (m *Motion) Reset() {
	m.waiting = false
	m.blurred = false
}

// Span returns how long an animation of a span runs: the span, or none while the TUI does not
// animate.
//
// Parameters:
//   - span: the animation's span.
//
// Returns:
//   - [time.Duration]: how long the animation runs.
func (m *Motion) Span(span time.Duration) time.Duration {
	if m == nil || !m.on {
		return 0
	}

	return span
}

// frame takes a frame and returns the command for the next while an animation runs.
//
// Returns:
//   - tea.Cmd: the command that delivers the next [FrameMsg], or nil once every animation has ended.
func (m *Motion) frame() tea.Cmd {
	m.waiting = false

	if !m.on || !m.now().Before(m.until) {
		return nil
	}

	return m.next()
}

// next returns the command that delivers the next frame, unless one is pending.
//
// Returns:
//   - tea.Cmd: the command, or nil while a frame is pending.
func (m *Motion) next() tea.Cmd {
	if m.waiting {
		return nil
	}

	m.waiting = true

	interval := focusedFrame
	if m.blurred {
		interval = blurredFrame
	}

	return tea.Tick(interval, func(time.Time) tea.Msg { return FrameMsg{} })
}

// EaseIn returns the eased share of an animation that speeds up from rest, a cubic curve.
//
// Parameters:
//   - progress: the share of the span that has passed, from 0 to 1.
//
// Returns:
//   - float64: the eased share, from 0 to 1.
func EaseIn(progress float64) float64 {
	return progress * progress * progress
}

// EaseOut returns the eased share of an animation that slows down to rest, a cubic curve.
//
// Parameters:
//   - progress: the share of the span that has passed, from 0 to 1.
//
// Returns:
//   - float64: the eased share, from 0 to 1.
func EaseOut(progress float64) float64 {
	left := 1 - progress

	return 1 - left*left*left
}
