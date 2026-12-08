// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// DetachMsg quits the TUI without a quit key, as when another terminal takes it over or gofi stops.
// It stops nothing but the TUI.
type DetachMsg struct{}

// Quit holds the quit rules of a TUI: the last key press, which tells a quit from a close, and
// what q does.
//
// An attached TUI stops gofi serve as it quits on Q or ctrl+c, or on q while ui.q says q quits
// gofi. Any other way out stops nothing.
type Quit struct {
	// stopServe stops gofi serve, or is nil for a TUI that is gofi itself.
	stopServe func()
	// lastKey is the last key press, which tells a quit from a close.
	lastKey string
	// quits reports whether the "q" key quits gofi serve, as the ui.q setting last said.
	quits bool
}

// NewQuit returns the quit rules of a TUI that has pressed no key yet.
//
// Parameters:
//   - stopServe: stops gofi serve, or nil for a TUI that is gofi itself.
//   - quits: the ui.q setting as the TUI starts, true when q quits gofi serve rather than
//     closing the TUI.
//
// Returns:
//   - *Quit: the rules.
func NewQuit(stopServe func(), quits bool) *Quit {
	return &Quit{stopServe: stopServe, lastKey: "", quits: quits}
}

// Filter decides, as the TUI quits, whether gofi serve stops with it. Run hands it to
// [tea.WithFilter]. Every message but the quit passes untouched.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Msg: the message, unchanged.
//
//nolint:ireturn // [tea.WithFilter] takes a filter that returns a tea.Msg.
func (q *Quit) Filter(msg tea.Msg) tea.Msg {
	if _, ok := msg.(tea.QuitMsg); ok {
		q.stop()
	}

	return msg
}

// Note keeps the last key press, which tells a quit from a close. It quits the TUI on a
// DetachMsg.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the quit a DetachMsg starts, or nil.
//   - bool: whether the message was a DetachMsg, which goes no further.
func (q *Quit) Note(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		q.lastKey = msg.String()

		return nil, false
	case DetachMsg:
		return q.detach(), true
	default:
		return nil, false
	}
}

// Reset forgets the last key press, as for a TUI that opens on another terminal. What q does
// stays as the settings last said.
func (q *Quit) Reset() {
	q.lastKey = ""
}

// SetQuits takes the ui.q setting after a change of the settings.
//
// Parameters:
//   - quits: true when q quits gofi serve rather than closing the TUI.
func (q *Quit) SetQuits(quits bool) {
	q.quits = quits
}

// detach quits the TUI on a DetachMsg, leaving gofi serve running.
//
// Returns:
//   - tea.Cmd: the quit.
func (q *Quit) detach() tea.Cmd {
	q.lastKey = ""

	return tea.Quit
}

// stop stops gofi serve as an attached TUI quits on Q or ctrl+c, or on q when ui.q says q quits
// gofi. Any other way out, such as a DetachMsg, stops nothing. A TUI that is gofi itself stops
// nothing either.
func (q *Quit) stop() {
	if q.stopServe == nil {
		return
	}

	switch q.lastKey {
	case keymap.QuitGofi, keymap.QuitGofiShift, keymap.Quit:
		q.stopServe()
	case keymap.Close:
		if q.quits {
			q.stopServe()
		}
	default:
		// The TUI quit some other way, which leaves gofi serve running.
	}
}
