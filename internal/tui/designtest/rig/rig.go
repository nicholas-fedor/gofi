// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
	"github.com/nicholas-fedor/gofi/internal/tui"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
)

// Config is what a rig builds the TUI over. Its zero value builds the TUI over the local files of
// the session's empty index.
type Config struct {
	// Settings are stored by name before the TUI is built, over the rig's own: ui.appearance dark
	// and ui.first_run false. So the TUI draws in gofi dark and shows no first run unless a test
	// asks for them.
	Settings map[string]string
	// Options changes the options the TUI is built from, such as to hand it a fake keeper, or is
	// nil to change nothing.
	Options func(opts *tui.Options)
	// Sources are the sources the TUI lists, the local files first and then the others by name,
	// or nil for the local files of the session's index.
	Sources []source.Connection
	// HoldTimers leaves each command that waits on a timer waiting until the test ends, so a
	// toast stays up while the test reads the frame.
	HoldTimers bool
}

// Rig is the whole TUI, built for a test.
//
// It runs every command a step starts one at a time, in the order the steps start them.
//
// A rig is built and driven inside a [synctest.Test] bubble, so the TUI reads the bubble's fake
// clock. A timer, such as a toast's timeout or the debounce of a search, ends as soon as every
// goroutine of the bubble waits, so Run costs no real time for it. A test moves the clock with
// [time.Sleep], such as to keep two clicks from pairing as a double-click. The bubble's clock
// starts at midnight UTC on 2000-01-01, so a test that reads the ages the design boards show
// first sleeps until [library.BoardNow].
type Rig struct {
	// tb is the test the rig serves.
	tb testing.TB
	// model is the TUI's root model.
	model *tui.Model
	// sources lists the sources the TUI lists, which Put changes.
	sources *source.Registry
	// listings follows the sources, so Put hands the TUI what they list after each change.
	listings <-chan source.Listing
	// Ctrl is the playback controller the TUI drives, for setting expectations and reading the
	// calls it was asked.
	Ctrl *mocks.MockControls
	// Session is the session the TUI keeps its settings and its index in.
	Session *session.Session
	// holdTimers is whether Run leaves the commands that wait on a timer waiting.
	holdTimers bool
}

// runMessages is the most messages one [Rig.Run] hands the TUI before it fails the test.
const runMessages = 1000

// New builds the TUI over cfg, without a window size, so nothing is loaded yet. It is called
// inside a [synctest.Test] bubble.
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

	sess, err := session.Open(ctx, tb.TempDir())
	require.NoError(tb, err)
	tb.Cleanup(func() { assert.NoError(tb, sess.Close()) })

	stored := map[string][]string{settings.AppearanceKey: {"dark"}, settings.FirstRunKey: {"false"}}
	for name, value := range cfg.Settings {
		stored[name] = []string{value}
	}

	_, err = sess.Settings.SetAll(ctx, stored)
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
		holdTimers: cfg.HoldTimers,
	}

	opts := built.options()
	if cfg.Options != nil {
		cfg.Options(opts)
	}

	built.model, err = tui.New(ctx, built.Ctrl, opts)
	require.NoError(tb, err)

	// The first listing is the one the TUI was built with.
	built.listings = registry.Subscribe(ctx)
	<-built.listings

	return built
}

// Cell returns where text first shows on the frame, reading the rows top down, and fails the test
// when it does not show.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - col: the column of the text's first cell.
//   - row: its row.
//
//nolint:nonamedreturns // Same-type returns need names.
func (r *Rig) Cell(text string) (col, row int) {
	r.tb.Helper()

	rows := r.Lines()

	for at, line := range rows {
		if before, _, ok := strings.Cut(line, text); ok {
			return canvas.Width(before), at
		}
	}

	require.Failf(r.tb, "text not on the frame", "%q in\n%s", text, strings.Join(rows, "\n"))

	return 0, 0
}

// Click presses and releases the left button at a cell, and runs every command each starts. Two
// clicks on one zone pair as a double-click unless the test sleeps between them.
//
// Parameters:
//   - col: the cell's column.
//   - row: the cell's row.
func (r *Rig) Click(col, row int) {
	r.tb.Helper()

	r.Send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0})
	r.Send(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0})
}

// Frame returns the frame the TUI shows as plain text, one row per line.
//
// Returns:
//   - string: the rows, joined by newlines.
func (r *Rig) Frame() string {
	return strings.Join(r.Lines(), "\n")
}

// Key returns the press of a key by the name [tea.KeyPressMsg.String] gives it, so the press reads
// back as that name. It fails the test for a name that names no key.
//
// Parameters:
//   - name: the name, such as enter, space, ctrl+r, shift+left or a.
//
// Returns:
//   - tea.KeyPressMsg: the key press.
func (r *Rig) Key(name string) tea.KeyPressMsg {
	r.tb.Helper()

	press, ok := keyPress(name)
	require.True(r.tb, ok, "%q names no key", name)

	return press
}

// Lines returns the rows of the frame the TUI shows, as plain text, each as wide as the window.
//
// Returns:
//   - []string: the rows.
func (r *Rig) Lines() []string {
	rows := r.Rows()
	for i, row := range rows {
		rows[i] = ansi.Strip(row)
	}

	return rows
}

// Press presses keys one after another, by the names [tea.KeyPressMsg.String] gives them, and
// runs every command each starts.
//
// Parameters:
//   - keys: the names, such as enter, ctrl+r or a.
func (r *Rig) Press(keys ...string) {
	r.tb.Helper()

	for _, key := range keys {
		r.Send(r.Key(key))
	}
}

// Put lists a source in place of any with its key, as an add, a sign-in again or an edit puts it
// in the registry. The TUI takes the listing that follows, as the running program does, and runs
// every command it starts.
//
// Parameters:
//   - conn: the source.
func (r *Rig) Put(conn *source.Connection) {
	r.tb.Helper()

	r.sources.Put(conn)

	select {
	case listing := <-r.listings:
		r.Send(ask.ListedMsg{Listing: listing})
	default:
		require.Fail(r.tb, "the registry publishes no listing after a put")
	}
}

// Rows returns the rows of the frame the TUI shows as the terminal gets them, with the escape
// sequences that style each run of cells. [designtest.StyleAt] reads the style of a text on a row,
// and [designtest.CellStyle] reads the style of a cell.
//
// Returns:
//   - []string: the rows.
func (r *Rig) Rows() []string {
	return strings.Split(r.View().Content, "\n")
}

// Run runs cmd and every command the messages it delivers start until no command is left.
//
// It hands each message to the TUI and returns what the commands write to the terminal. Each
// [tea.RawMsg] is written and then handed to the TUI, as the program does. A raw write that holds
// no text fails the test. It unpacks batches as the program does, and runs their commands in
// order, one at a time. A command that waits on a timer returns once the bubble's clock reaches
// it, which costs no real time. A rig built with [Config.HoldTimers] leaves such a command
// waiting instead, and the command returns as the test ends.
//
// Commands that never settle fail the test rather than hang it. A run that hands the TUI more than
// 1,000 messages fails and names the type of the last message. A command that blocks for good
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

	for len(waiting) > 0 {
		next := waiting[0]

		waiting = waiting[1:]

		if next == nil {
			continue
		}

		switch msg := r.deliver(next).(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			waiting = append(waiting, msg...)
		default:
			handled++

			if handled > runMessages {
				require.Failf(r.tb, "the commands do not settle", "%d messages, the last a %T", handled, msg)
			}

			if raw, ok := msg.(tea.RawMsg); ok {
				text, isText := raw.Msg.(string)
				require.True(r.tb, isText, "the TUI writes text, not a %T", raw.Msg)
				written.WriteString(text)
			}

			waiting = append(waiting, r.Update(msg))
		}
	}

	return written.String()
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

// Size gives the TUI a window size and runs every command it starts, so the pages the first frame
// asks for land.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
func (r *Rig) Size(width, height int) {
	r.tb.Helper()

	r.Send(tea.WindowSizeMsg{Width: width, Height: height})
}

// Start runs the command the TUI starts with, as the program does before the first message, and
// every command it leads to.
func (r *Rig) Start() {
	r.tb.Helper()

	r.Run(r.model.Init())
}

// Update hands the TUI a message and returns the command it starts, without running it, for a
// test that runs it itself or checks there is none.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command, or nil.
func (r *Rig) Update(msg tea.Msg) tea.Cmd {
	_, cmd := r.model.Update(msg)

	return cmd
}

// View returns what the TUI shows: the frame, the window title and the mouse mode.
//
// Returns:
//   - tea.View: the view.
func (r *Rig) View() tea.View {
	return r.model.View()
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
//
//nolint:ireturn // A command delivers any message the TUI takes.
func (r *Rig) deliver(cmd tea.Cmd) tea.Msg {
	if !r.holdTimers {
		return cmd()
	}

	answer := make(chan tea.Msg, 1)

	go func() { answer <- cmd() }()

	synctest.Wait()

	select {
	case msg := <-answer:
		return msg
	default:
		r.tb.Cleanup(func() { <-answer })

		return nil
	}
}

// options returns the options of a TUI over the rig's session and sources: its settings, its
// directories and its index, with a stations library over its store and no accounts. The TUI logs
// nothing.
//
// Returns:
//   - *tui.Options: the options.
func (r *Rig) options() *tui.Options {
	sess, kept := r.Session, stations.NewLibrary(r.Session.Store)

	return &tui.Options{
		Log: zerolog.Nop(), Sources: r.sources, Events: nil, Stop: nil,
		Radio: tui.RadioOptions{Stations: kept, Listing: kept, Directory: nil, Picks: nil},
		Hooks: tui.SettingsHooks{
			Scanner: nil, Scrobble: nil, Terminals: nil, Desktop: nil, Dirs: sess.Dirs,
			Platform: platform.Features{Integrations: false, Attach: false},
		},
		Accounts: nil, Backend: sess,
		Library: scan.NewIndexer(&scan.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: nil, Log: nil, Progress: nil, Scanned: nil,
		}),
		SignIn: nil, YouTube: tui.YouTubeTools{Probe: nil, Browsers: nil}, Secrets: nil, ThemeFiles: nil,
		Covers: nil, FFmpeg: nil, Settings: sess.Settings, Playlists: nil, Favorites: nil, History: nil,
	}
}
