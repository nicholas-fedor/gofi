// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
	"github.com/nicholas-fedor/gofi/internal/tui"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/screen"
)

// Rig is the whole TUI, built for a test.
//
// It runs every command a step starts one at a time, in the order the steps start them.
//
// A rig is built and driven inside a [synctest.Test] bubble, where the TUI reads the bubble's fake
// clock, which a test moves with [time.Sleep]. A timer, such as a toast's timeout or the debounce
// of a search, ends as soon as every goroutine of the bubble waits, so Run costs no real time for
// it.
//
// The bubble's clock starts at midnight UTC on 2000-01-01, so a test that reads the ages the design
// boards show first sleeps until [library.BoardNow].
type Rig struct {
	// tb is the test the rig serves.
	tb testing.TB
	// model is the TUI's root model.
	model *tui.Program
	// sources lists the sources the TUI lists, which Put changes.
	sources *source.Registry
	// listings follows the sources, so Put hands the TUI what they list after each change.
	listings <-chan source.Listing
	// Ctrl is the playback controller the TUI drives, for setting expectations and reading the
	// calls it was asked.
	Ctrl *mocks.MockControls
	// Session is the session the TUI keeps its settings and its index in.
	Session *session.Session
	// states are the playback snapshots an attached program hears, or nil for none.
	states playback.Subscriber
	// holdTimers is whether Run leaves the commands that wait on a timer waiting.
	holdTimers bool
}

// runMessages is the most messages one [Rig.Run] hands the TUI before it fails the test.
const runMessages = 1000

// New builds the TUI over a config inside a [synctest.Test] bubble, with no window size yet and
// nothing loaded.
//
// Parameters:
//   - tb: the test of the bubble, whose context the TUI runs under.
//   - cfg: what to build the TUI over.
//
// Returns:
//   - *Rig: the rig.
func New(tb testing.TB, cfg *Config) *Rig {
	tb.Helper()

	ctx := tb.Context()

	sess := cfg.Session
	if sess == nil {
		opened, err := session.Open(ctx, storetest.DataDir(tb))
		require.NoError(tb, err)
		tb.Cleanup(func() { assert.NoError(tb, opened.Close()) })

		sess = opened
	}

	stored := map[string][]string{
		settings.AppearanceKey: {"dark"}, settings.FirstRunKey: {"false"}, settings.MotionKey: {"false"},
	}
	for name, value := range cfg.Settings {
		stored[name] = []string{value}
	}

	_, err := sess.Settings.SetAll(ctx, stored)
	require.NoError(tb, err)

	listed := cfg.Sources
	if listed == nil {
		listed = []source.Connection{index.NewConnection(sess.Store)}
	}

	registry := source.NewRegistry()
	for i := range listed {
		registry.Put(&listed[i])
	}

	built := &Rig{
		tb: tb, model: nil, sources: registry, listings: nil, Ctrl: mocks.NewMockControls(tb), Session: sess,
		states: cfg.States, holdTimers: cfg.HoldTimers,
	}

	opts := built.options(cfg)
	if cfg.Options != nil {
		cfg.Options(opts)
	}

	built.model, err = tui.New(ctx, built.Ctrl, opts)
	require.NoError(tb, err)

	// The TUI takes the first listing as the running program hands it over.
	built.listings = registry.Subscribe(ctx)
	built.Send(ask.ListedMsg{Listing: <-built.listings})

	return built
}

// HoldTimers leaves each command that waits on a timer from now on waiting until the test ends.
//
// A test calls it once the TUI shows what it starts with. The toasts the TUI shows as it starts
// then time out before the timers are held.
func (r *Rig) HoldTimers() {
	r.holdTimers = true
}

// Run runs a command and every command the messages it delivers start until no command is left.
//
// It hands each message to the TUI and returns what the commands write to the terminal. Each
// [tea.RawMsg] is written as it prints and then handed to the TUI. It runs the commands of a batch or
// a sequence in order, one at a time, before any command that waits.
//
// A command that waits on a timer returns once the timer ends on the bubble's clock, at no real
// time. A rig built with [Config.HoldTimers] leaves such a command waiting instead, with the rest of
// its sequence, and the command returns as the test ends.
//
// Commands that never settle fail the test rather than hang it. A run that hands the TUI more than
// 1,000 messages fails and names the type of the last message. A command that blocks forever
// fails the bubble as a deadlock.
//
// Parameters:
//   - cmd: the first command, or nil.
//
// Returns:
//   - string: the text of each raw write, in the order the commands deliver them, or "" for none.
func (r *Rig) Run(cmd tea.Cmd) string {
	r.tb.Helper()

	var written strings.Builder

	waiting, handled := []tea.Cmd{cmd}, 0

	take := func(msg tea.Msg) {
		handled++

		if handled > runMessages {
			require.Failf(r.tb, "the commands do not settle", "%d messages, the last a %T", handled, msg)
		}

		// The program writes what the message prints as and then hands it to the model.
		if raw, ok := msg.(tea.RawMsg); ok {
			_, _ = fmt.Fprint(&written, raw.Msg) // A builder never fails to write.
		}

		waiting = append(waiting, r.Update(msg))
	}

	for len(waiting) > 0 {
		next := waiting[0]

		waiting = waiting[1:]

		r.unpack(next, take)
	}

	return written.String()
}

// Screen returns the TUI's root model, for a test that reads what the model keeps between messages.
//
// A test reads from it the command the TUI starts with and the frame drawn anew. It also makes the
// TUI ready for another terminal and reads what the TUI writes as it quits.
//
// Returns:
//   - *screen.Model: the model.
func (r *Rig) Screen() *screen.Model {
	return r.model.Model
}

// Send hands the TUI a message and returns what the commands it starts write to the terminal.
//
// It runs the commands as [Rig.Run] does.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - string: the text of each raw write the commands deliver, in order, or "" for none.
func (r *Rig) Send(msg tea.Msg) string {
	r.tb.Helper()

	return r.Run(r.Update(msg))
}

// Size gives the TUI a window size and runs every command it starts, which loads the pages the
// first frame needs.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
func (r *Rig) Size(width, height int) {
	r.tb.Helper()

	r.Send(tea.WindowSizeMsg{Width: width, Height: height})
}

// Start runs the command the TUI starts with and every command it leads to.
func (r *Rig) Start() {
	r.tb.Helper()

	r.Run(r.model.Init())
}

// Update hands the TUI a message through its filter, which may drop it, and returns the command it
// starts, without running it, for a test that runs it itself or checks there is none.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command, or nil.
func (r *Rig) Update(msg tea.Msg) tea.Cmd {
	msg = r.model.Filter(msg)
	if msg == nil {
		return nil
	}

	_, cmd := r.model.Update(msg)

	return cmd
}

// deliver runs a command and returns the message it delivers.
//
// A rig that holds timers runs the command on a goroutine of its own and waits until every
// goroutine of the bubble blocks. A command that has not returned by then waits on a timer. The
// rig leaves it waiting until the test ends and drops its message.
//
// Parameters:
//   - cmd: the command.
//
// Returns:
//   - tea.Msg: the message, or nil for none or for a command left waiting.
//   - bool: whether the command returned.
//
//nolint:ireturn // A command delivers any message the TUI takes.
func (r *Rig) deliver(cmd tea.Cmd) (tea.Msg, bool) {
	if !r.holdTimers {
		return cmd(), true
	}

	answer := make(chan tea.Msg, 1)

	go func() { answer <- cmd() }()

	synctest.Wait()

	select {
	case msg := <-answer:
		return msg, true
	default:
		r.tb.Cleanup(func() { <-answer })

		return nil, false
	}
}

// unpack runs a command, and the commands of a batch or a sequence it delivers, and hands on each
// message as it comes. A command left waiting holds back the rest of its sequence, and nothing of its
// batch.
//
// Parameters:
//   - cmd: the command, or nil.
//   - take: takes each message.
//
// Returns:
//   - bool: whether every command returned.
func (r *Rig) unpack(cmd tea.Cmd, take func(tea.Msg)) bool {
	if cmd == nil {
		return true
	}

	msg, returned := r.deliver(cmd)

	cmds, several := designtest.Commands(msg)
	if !several {
		if msg != nil {
			take(msg)
		}

		return returned
	}

	_, batch := msg.(tea.BatchMsg)

	for _, each := range cmds {
		returned = r.unpack(each, take) && returned
		if !returned && !batch {
			break
		}
	}

	return returned
}
