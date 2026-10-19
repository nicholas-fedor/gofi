// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"sync"

	tea "charm.land/bubbletea/v2"
)

// router hands the TUI of gofi serve what reaches it outside its program, the results of its
// commands and the changes the events tell of, to the program that runs it now. A model that
// opens again as it was left runs in a new program on each terminal, so a result that lands
// after its terminal closed, such as a page loaded or a toast's timer, reaches the next one.
// While no terminal is attached, the router keeps what lands, the latest scan progress and
// watch status alone.
type router struct {
	// send hands a message to the program that runs now, or is nil while none runs.
	send func(tea.Msg)
	// kept is what landed while no program ran, in order.
	kept []tea.Msg
	// gen counts the programs, so a command knows whether the program that started it runs.
	gen uint64
	// mu guards every field.
	mu sync.Mutex
}

// routed is the model as a routed program runs it: its commands go through the router.
type routed struct {
	// model is the model.
	model *Model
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

// Update hands msg to the model, with its commands routed.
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

// deliver hands msg to the program that runs now, or keeps it until one runs.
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

// keep holds msg until a program runs. A scan's progress or the watch's status replaces the
// one held. r.mu is held.
//
// Parameters:
//   - msg: the message.
func (r *router) keep(msg tea.Msg) {
	for i, held := range r.kept {
		if sameKind(held, msg) {
			r.kept[i] = msg

			return
		}
	}

	r.kept = append(r.kept, msg)
}

// route takes the result of a command a program started. While that program runs, the result
// is its own. Once it has ended, the result goes to the program that runs now, or is kept, and
// a quit is dropped. A batch's commands are routed for the same program.
//
// Parameters:
//   - gen: the program that started the command.
//   - msg: the result.
//
// Returns:
//   - tea.Msg: the result for the program that started the command, or nil when it went
//     elsewhere.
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

// wrap routes cmd's result for the program that runs now.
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

// wrapFor routes cmd's result for the program gen.
//
// Parameters:
//   - gen: the program that runs cmd.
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

// sameKind reports whether two messages are a scan's progress, or the watch's status, of which
// only the latest is worth keeping.
//
// Parameters:
//   - held: a message held.
//   - msg: a new message.
//
// Returns:
//   - bool: whether msg replaces held.
func sameKind(held, msg tea.Msg) bool {
	switch msg.(type) {
	case scanProgressMsg:
		_, ok := held.(scanProgressMsg)

		return ok
	case libraryWatchMsg:
		_, ok := held.(libraryWatchMsg)

		return ok
	default:
		return false
	}
}
