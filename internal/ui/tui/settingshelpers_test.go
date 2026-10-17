// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// parsingStore is a settings store that keeps nothing: it records each write and answers with
// the value the built-in settings parse it to, or with err.
type parsingStore struct {
	// err fails every write when set.
	err error
	// writes records each write, as key=value with the values joined by commas.
	writes []string
	// mu guards writes.
	mu sync.Mutex
}

// fakeLister lists the settings it holds, or fails with err.
type fakeLister struct {
	// err fails every read when set.
	err error
	// values are what List returns.
	values []settings.Value
}

// sectionRig is the Settings view of a settings section board over a parsing store.
type sectionRig struct {
	// state is the view.
	state *settingsState
	// store records the writes.
	store *parsingStore
}

// The fakes stand in for the settings.
var (
	_ settingSetter = (*parsingStore)(nil)
	_ settingLister = (*fakeLister)(nil)
)

// List returns the values, or err.
func (f *fakeLister) List(context.Context) ([]settings.Value, error) {
	return f.values, f.err
}

// Set records the write and parses it as the built-in settings do.
func (p *parsingStore) Set(_ context.Context, key string, args []string) (settings.Value, error) {
	p.mu.Lock()
	p.writes = append(p.writes, key+"="+strings.Join(args, ","))
	p.mu.Unlock()

	if p.err != nil {
		return settings.Value{}, p.err
	}

	def, err := settings.Builtin().Lookup(key)
	if err != nil {
		return settings.Value{}, err
	}

	text, err := def.Parse(args)
	if err != nil {
		return settings.Value{}, err
	}

	return settings.Value{Text: text, Def: def, Default: false}, nil
}

// taken returns the writes made so far.
func (p *parsingStore) taken() []string {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]string(nil), p.writes...)
}

// newSectionRig returns the Settings view a settings section board shows, writing to a parsing
// store, with its calls run at once under the test's context.
func newSectionRig(t *testing.T, board string) *sectionRig {
	t.Helper()

	rig := &sectionRig{state: settingsBoardState(t, board), store: &parsingStore{err: nil, writes: nil, mu: sync.Mutex{}}}
	rig.state.store = rig.store

	return rig
}

// press sends keys to the view in turn, runs what each starts, and lands the writes and reads
// back in the view, returning every other message the keys led to.
func (r *sectionRig) press(t *testing.T, keys ...string) []tea.Msg {
	t.Helper()

	others := make([]tea.Msg, 0, len(keys))

	for _, key := range keys {
		cmd, _ := r.state.key(key)
		others = append(others, r.land(t, cmd)...)
	}

	return others
}

// land runs a command and lands its writes and reads in the view, returning every other
// message it led to.
func (r *sectionRig) land(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	var others []tea.Msg

	for _, msg := range runCmds(cmd) {
		switch msg := msg.(type) {
		case settingWrittenMsg:
			require.NoError(t, msg.err)
			r.state.landWritten(&msg)
		case settingsReadMsg:
			r.state.landValues(&msg)
		default:
			others = append(others, msg)
		}
	}

	return others
}

// runCmds runs a command, and each command of a batch, and returns the messages they deliver,
// leaving out nil ones.
func runCmds(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg

		for _, each := range batch {
			msgs = append(msgs, runCmds(each)...)
		}

		return msgs
	}

	if msg == nil {
		return nil
	}

	return []tea.Msg{msg}
}

// settingsDB opens a fresh database with its settings, closed when the test ends.
func settingsDB(t *testing.T) (*store.Store, *settings.Settings) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db, settings.New(db, settings.Builtin())
}

// settingsModel returns a full-layout model with real settings over a fresh database and opts
// applied on top, its Settings view open, and the settings read into it.
func settingsModel(t *testing.T, opts func(*Options)) (*Model, *settings.Settings) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	_, cfg := settingsDB(t)

	admin := &fakeAdmin{
		accountsErr: nil, backendErr: nil, foldersErr: nil, searchErr: nil, removeErr: nil, backend: "",
		accounts: nil, folders: nil, searched: nil, removed: nil,
	}
	options := &Options{
		Sources: nil, Themes: themes, Theme: "gofi", Appearance: appearanceDark, Log: zerolog.Nop(),
		Settings: cfg, Mouse: true, Admin: admin,
	}
	if opts != nil {
		opts(options)
	}

	m := NewModel(t.Context(), nil, options)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.Update(stateMsg(designtest.State()))

	for _, msg := range runCmds(m.openSettings()) {
		m.Update(msg)
	}

	return m, cfg
}

// update sends a message to the model and runs what it starts, sending each message back in
// turn until no more come. The tests that use it start no timer, which would wait.
func update(m *Model, msg tea.Msg) {
	pending := []tea.Msg{msg}

	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		_, cmd := m.Update(next)
		pending = append(pending, runCmds(cmd)...)
	}
}

// fakeLinks reports the links it holds, or fails with err.
type fakeLinks struct {
	// err fails every read when set.
	err error
	// statuses are what ScrobbleStatuses returns.
	statuses []scrobble.Status
}

// ScrobbleStatuses returns the statuses, or err.
func (f *fakeLinks) ScrobbleStatuses(context.Context) ([]scrobble.Status, error) {
	return f.statuses, f.err
}
