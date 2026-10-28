// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"sync"

	tea "charm.land/bubbletea/v2"

	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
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

// keep holds msg until a program runs. A change of a kind already held takes the held one's
// place, as [merged] joins them, so a long detach keeps one of each. r.mu is held.
//
// Parameters:
//   - msg: the message.
func (r *router) keep(msg tea.Msg) {
	for i, held := range r.kept {
		if joined, ok := merged(held, msg); ok {
			r.kept[i] = joined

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

// merged joins a change that lands while no program runs with one held of the same kind: the
// latest scan progress, watch status, and change of the favorites, history, playlists or stations
// stand for the earlier ones, a scan's end keeps whether any scan changed a track, and each
// source's place in search keeps its latest.
//
// Parameters:
//   - held: the change held.
//   - msg: the change that landed.
//
// Returns:
//   - tea.Msg: the change to hold in held's place.
//   - bool: whether msg joins held, false for a change of another kind or of none.
//
//nolint:ireturn // The changes are messages of their own types, as bubbletea takes them.
func merged(held, msg tea.Msg) (tea.Msg, bool) {
	switch msg := msg.(type) {
	case libraryScannedMsg:
		earlier, ok := held.(libraryScannedMsg)

		return libraryScannedMsg{err: msg.err, changed: earlier.changed || msg.changed}, ok
	case sourcesview.SearchMsg:
		earlier, ok := held.(sourcesview.SearchMsg)

		return msg, ok && earlier.Key == msg.Key
	default:
		return msg, latestWins(held, msg)
	}
}

// latestWins reports whether a change stands for an earlier one of its kind, as the latest scan
// progress, watch status and change of the favorites, history, playlists or stations do.
//
// Parameters:
//   - held: the change held.
//   - msg: the change that landed.
//
// Returns:
//   - bool: whether msg is of such a kind, and of held's.
func latestWins(held, msg tea.Msg) bool {
	switch msg.(type) {
	case scanProgressMsg:
		return is[scanProgressMsg](held)
	case libraryWatchMsg:
		return is[libraryWatchMsg](held)
	case favoritesChangedMsg:
		return is[favoritesChangedMsg](held)
	case historyChangedMsg:
		return is[historyChangedMsg](held)
	case playlistsChangedMsg:
		return is[playlistsChangedMsg](held)
	case stationsChangedMsg:
		return is[stationsChangedMsg](held)
	default:
		return false
	}
}

// is reports whether a message is of type T.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether msg is a T.
func is[T any](msg tea.Msg) bool {
	_, ok := msg.(T)

	return ok
}
