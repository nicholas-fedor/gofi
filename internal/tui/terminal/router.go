// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"sync"

	tea "charm.land/bubbletea/v2"
)

// router passes the messages for the model of gofi serve to the program that runs the model now.
//
// Those messages are the results of the model's commands and what the program follows.
//
// A model that opens again as it was left runs in a new program on each terminal. A result that
// arrives after its terminal closed, such as a page loaded or a toast's timer, is delivered to the
// next program.
//
// While no terminal is attached, the router keeps what arrives, in order. What the model follows
// from outside waits in the model's own subscriptions meanwhile. Of that, the router keeps only
// what was being delivered as the program ended.
type router struct {
	// send hands a message to the program that runs now, or is nil while none runs.
	send func(tea.Msg)
	// kept is what landed while no program ran, in order.
	kept []tea.Msg
	// gen counts the programs, which tells whether the program that started a command still runs.
	gen uint64
	// mu guards every field.
	mu sync.Mutex
}

// routed is the model as a routed program runs it, with its commands going through the router.
type routed struct {
	// model is the TUI's root model.
	model tea.Model
	// route is the router.
	route *router
}

// newRouter returns a router with no program running.
//
// Returns:
//   - *router: the router.
func newRouter() *router {
	return &router{send: nil, kept: nil, gen: 0, mu: sync.Mutex{}}
}

// Init starts the model, with its commands routed.
//
// Returns:
//   - tea.Cmd: the model's commands.
func (r routed) Init() tea.Cmd {
	return r.route.wrap(r.model.Init())
}

// Update passes the message to the model, with its commands routed.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Model: the routed model.
//   - tea.Cmd: the model's commands.
//
//nolint:ireturn // The [tea.Model] interface requires returning tea.Model.
func (r routed) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := r.model.Update(msg)

	return r, r.route.wrap(cmd)
}

// View draws the model.
//
// Returns:
//   - tea.View: the model's view.
func (r routed) View() tea.View {
	return r.model.View()
}

// attach makes send the program that runs now.
//
// Parameters:
//   - send: hands a message to the program, such as [tea.Program.Send].
//
// Returns:
//   - []tea.Msg: what landed while no program ran, for the program to take once it runs.
func (r *router) attach(send func(tea.Msg)) []tea.Msg {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.gen++

	r.send = send

	kept := r.kept

	r.kept = nil

	return kept
}

// deliver passes the message to the program that runs now, or keeps it until one runs.
//
// Parameters:
//   - msg: the message.
func (r *router) deliver(msg tea.Msg) {
	r.mu.Lock()

	send := r.send

	if send == nil {
		r.keep(msg)
	}

	r.mu.Unlock()

	if send != nil {
		send(msg)
	}
}

// detach notes that the program that ran has ended.
func (r *router) detach() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.send = nil
}

// keep stores the message until a program runs. The caller must have locked the router.
//
// Parameters:
//   - msg: the message.
func (r *router) keep(msg tea.Msg) {
	r.kept = append(r.kept, msg)
}

// route takes the result of a command a program started.
//
// While that program runs, the result is its own. Once it has ended, the result goes to the program
// that runs now or is kept, except a quit, which is dropped. A batch's commands are routed for the
// same program.
//
// Parameters:
//   - gen: the program that started the command.
//   - msg: the result.
//
// Returns:
//   - tea.Msg: the result for the program that started the command, or nil when it went elsewhere.
//
//nolint:ireturn // A command returns a tea.Msg.
func (r *router) route(gen uint64, msg tea.Msg) tea.Msg {
	if batch, ok := msg.(tea.BatchMsg); ok {
		wrapped := make(tea.BatchMsg, 0, len(batch))

		for _, cmd := range batch {
			wrapped = append(wrapped, r.wrapFor(gen, cmd))
		}

		msg = wrapped
	}

	r.mu.Lock()

	current := gen == r.gen && r.send != nil
	r.mu.Unlock()

	_, quit := msg.(tea.QuitMsg)

	switch {
	case current:
		return msg
	case msg == nil, quit:
		return nil
	default:
		r.deliver(msg)

		return nil
	}
}

// wrap routes the result of a command for the program that runs now.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - tea.Cmd: the routed command, or nil.
func (r *router) wrap(cmd tea.Cmd) tea.Cmd {
	r.mu.Lock()

	gen := r.gen
	r.mu.Unlock()

	return r.wrapFor(gen, cmd)
}

// wrapFor routes the result of a command for one program.
//
// Parameters:
//   - gen: the program that runs the command.
//   - cmd: the command, or nil.
//
// Returns:
//   - tea.Cmd: the routed command, or nil.
func (r *router) wrapFor(gen uint64, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}

	return func() tea.Msg { return r.route(gen, cmd()) }
}
