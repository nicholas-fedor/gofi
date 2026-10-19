// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// detachMsg quits the TUI without a quit key, as when another terminal takes it over or gofi
// stops, so nothing else stops with it.
type detachMsg struct{}

// Settings the quit keys read.
const (
	// closeSetting is what q does: close the TUI, or quit gofi.
	closeSetting = "ui.q"
	// closeQuits is the closeSetting value that makes q quit gofi.
	closeQuits = "quit"
	// closeReadTimeout bounds the read of closeSetting as the TUI quits.
	closeReadTimeout = time.Second
	// detachGrace is how long a TUI has to quit on a detachMsg before its program is killed.
	detachGrace = 2 * time.Second
)

// quitFilter decides, as the TUI quits, whether gofi serve stops with it. Run hands it to
// [tea.WithFilter]. Every message but the quit passes untouched.
//
// Parameters:
//   - m: the model.
//   - msg: the message.
//
// Returns:
//   - tea.Msg: msg.
//
//nolint:ireturn // [tea.WithFilter] takes a filter that returns a tea.Msg.
func quitFilter(m *Model, msg tea.Msg) tea.Msg {
	if _, ok := msg.(tea.QuitMsg); ok {
		m.stopWithQuit()
	}

	return msg
}

// stopWithQuit stops gofi serve as an attached TUI quits on Q or ctrl+c, or on q when ui.q says
// q quits gofi. Any other way out, such as a detachMsg, stops nothing, and a TUI that is gofi
// itself stops nothing either.
func (m *Model) stopWithQuit() {
	if m.opts.Stop == nil {
		return
	}

	switch m.lastKey {
	case keymap.QuitGofi, keymap.QuitGofiShift, keymap.Quit:
		m.opts.Stop()
	case keymap.Close:
		if m.closeQuitsGofi() {
			m.opts.Stop()
		}
	default:
		// The TUI quit some other way, which leaves gofi serve running.
	}
}

// noteQuit keeps the last key press, which tells a quit from a close, and quits the TUI on a
// detachMsg.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the quit a detachMsg starts, or nil.
//   - bool: whether the message was a detachMsg, which goes no further.
func (m *Model) noteQuit(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		m.lastKey = msg.String()

		return nil, false
	case detachMsg:
		return m.detach(), true
	default:
		return nil, false
	}
}

// detach quits the TUI on a detachMsg, leaving gofi serve running.
//
// Returns:
//   - tea.Cmd: the quit.
func (m *Model) detach() tea.Cmd {
	m.lastKey = ""

	return tea.Quit
}

// endOnDone quits the program gracefully once ctx is canceled, and kills it when it has not
// quit after detachGrace. It returns once the program has ended.
//
// Parameters:
//   - ctx: the cancellation the program follows.
//   - running: canceled once the program has ended.
//   - send: hands a message to the program, such as [tea.Program.Send].
//   - kill: kills the program.
func endOnDone(ctx, running context.Context, send func(tea.Msg), kill func()) {
	select {
	case <-running.Done():
		return
	case <-ctx.Done():
	}

	send(detachMsg{})

	timer := time.NewTimer(detachGrace)
	defer timer.Stop()

	select {
	case <-running.Done():
	case <-timer.C:
		kill()
	}
}

// closeQuitsGofi reports whether ui.q makes q quit gofi.
//
// Returns:
//   - bool: whether q quits gofi, which a missing or unread setting does not.
func (m *Model) closeQuitsGofi() bool {
	if m.opts.Settings == nil {
		return false
	}

	ctx, cancel := context.WithTimeout(m.ctx, closeReadTimeout)
	defer cancel()

	value, err := m.opts.Settings.Get(ctx, closeSetting)
	if err != nil {
		m.log.Warn().Err(err).Msg("could not read what q does")

		return false
	}

	return value.Text == closeQuits
}

// reattach makes the model ready for another terminal: the covers and the sixel pictures forget
// the terminal before, the mouse forgets its zones and clicks, and no key was pressed yet.
func (m *Model) reattach() {
	m.view.artwork.Reattach()

	m.sixel = artwork.NewSixelPainter()
	m.pointer = newPointer(time.Now)
	m.lastKey = ""
}
