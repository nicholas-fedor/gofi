// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// firstMsg, secondMsg, and noteMsg are messages the tests send and route.
type (
	// firstMsg is one message.
	firstMsg struct{}
	// secondMsg is another message.
	secondMsg struct{}
	// noteMsg is a message with a text.
	noteMsg struct {
		// text is the message's text.
		text string
	}
	// detachedMsg is the fake model's detach message.
	detachedMsg struct{}
)

// fakeModel is a model a program hosts. It starts with a command that gives firstMsg and records
// each message. It answers a noteMsg with a command that gives secondMsg and quits on its detach
// message.
type fakeModel struct {
	// seen are the messages the model took, in order.
	seen []tea.Msg
	// reattached counts the calls of Reattach.
	reattached int
}

// The fake is a model a program hosts.
var _ Hosted = (*fakeModel)(nil)

// Init returns the command that gives firstMsg.
//
// Returns:
//   - tea.Cmd: the command.
func (*fakeModel) Init() tea.Cmd {
	return func() tea.Msg { return firstMsg{} }
}

// Update records the message and returns the command that answers it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Model: the model.
//   - tea.Cmd: the command that gives secondMsg, a quit, or nil.
func (f *fakeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	f.seen = append(f.seen, msg)

	switch msg.(type) {
	case noteMsg:
		return f, func() tea.Msg { return secondMsg{} }
	case detachedMsg:
		return f, tea.Quit
	default:
		return f, nil
	}
}

// View returns a view of one line.
//
// Returns:
//   - tea.View: the view.
func (*fakeModel) View() tea.View {
	return tea.NewView("fake")
}

// Follow follows nothing and returns once ctx ends.
//
// Parameters:
//   - ctx: cancellation.
//   - _: unused.
func (*fakeModel) Follow(ctx context.Context, _ func(tea.Msg)) {
	<-ctx.Done()
}

// Filter returns each message unchanged.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Msg: the message, unchanged.
func (*fakeModel) Filter(msg tea.Msg) tea.Msg {
	return msg
}

// Detach returns detachedMsg.
//
// Returns:
//   - tea.Msg: the message.
func (*fakeModel) Detach() tea.Msg {
	return detachedMsg{}
}

// Farewell returns a goodbye.
//
// Returns:
//   - string: the goodbye.
func (*fakeModel) Farewell() string {
	return "bye"
}

// Reattach counts the call.
func (f *fakeModel) Reattach() {
	f.reattached++
}
