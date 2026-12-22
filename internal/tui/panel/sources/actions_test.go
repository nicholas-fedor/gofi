// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Failures of the admin and the servers in the tests.
var (
	// errWrite is a failed write.
	errWrite = errors.New("disk full")
	// errUnreachable is a server that could not be reached.
	errUnreachable = errors.New("connection refused")
)

// landed runs a command of the view and hands the message it delivers back to the view.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the command.
//
// Returns:
//   - tea.Cmd: the view's next command.
func landed(t *testing.T, s *State, cmd tea.Cmd) tea.Cmd {
	t.Helper()

	require.NotNil(t, cmd)

	next, ok := s.Update(cmd())
	require.True(t, ok)

	return next
}

// TestSourcesTest covers t:
//   - it tests the focused server and reports the outcome for it.
//   - the card shows checking while the test runs.
//   - a second t waits for the first.
//
// A server that could not be built gives back its reason without a request, and the local files
// are not tested.
func TestSourcesTest(t *testing.T) {
	t.Parallel()

	signIn := fmt.Errorf("log in: %w", source.ErrSignIn)

	// tests lists each server and test outcome with the outcome reported for it.
	tests := []struct {
		// err is what the server's test returns.
		err error
		// want is the outcome reported for the server.
		want error
		// name names the case.
		name string
		// cursor is the card of the server.
		cursor int
		// requests is how many requests the test sends.
		requests int
	}{
		{name: "connected", err: nil, want: nil, cursor: 2, requests: 1},
		{name: "unreachable", err: errUnreachable, want: errUnreachable, cursor: 2, requests: 1},
		{name: "refused", err: signIn, want: source.ErrSignIn, cursor: 1, requests: 1},
		{name: "not built", err: nil, want: secrets.ErrNotFound, cursor: 3, requests: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := &accounts.TestedServer{Err: tt.err, Tests: 0}
			s, lineup, _, out := newTestState(t, boardList(server))
			s.cursor = tt.cursor

			src, ok := s.focusedSource()
			require.True(t, ok)

			cmd, taken := s.Key(keymap.Test, "")
			require.True(t, taken)
			require.NotNil(t, cmd)
			assert.Equal(t, sourcecard.CheckingCopy, s.statusOf(&src).Word)

			again, _ := s.Key(keymap.Test, "")
			assert.Nil(t, again, "a running test is not started twice")

			assert.Nil(t, landed(t, s, cmd))
			assert.Equal(t, tt.requests, server.Tests)

			reported, ok := lineup.reported[src.Key]
			require.True(t, ok, "the outcome is reported")

			if tt.want == nil {
				require.NoError(t, reported)
			} else {
				require.ErrorIs(t, reported, tt.want)
			}

			assert.NotEqual(t, sourcecard.CheckingCopy, s.statusOf(&src).Word)
			assert.Equal(t, tt.want != nil, out.Len() > 0, "failures are logged")
		})
	}

	s := testState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))

	cmd, ok := s.Key(keymap.Test, "")
	assert.True(t, ok)
	assert.Nil(t, cmd, "the local files are not tested")
	assert.Nil(t, s.test("nowhere:1"), "a source the lineup does not hold is not tested")

	quiet := testState(t, numbered(1))

	cmd, ok = quiet.Key(keymap.Test, "")
	assert.True(t, ok)
	assert.Nil(t, cmd, "a searcher that cannot be asked is not tested")
	assert.Empty(t, quiet.testing)
}

// TestSourcesEnter covers enter pressing the focused card's button:
//   - Test tests a server.
//   - Sign in asks the caller for the server's sign-in flow.
//   - the local files have no button.
func TestSourcesEnter(t *testing.T) {
	t.Parallel()

	server := &accounts.TestedServer{Err: nil, Tests: 0}
	s := testState(t, boardList(server))

	cmd, ok := s.Key(keymap.Enter, "")
	assert.True(t, ok)
	assert.Nil(t, cmd)

	s.cursor = 1

	cmd, _ = s.Key(keymap.Enter, "")
	landed(t, s, cmd)
	assert.Equal(t, 1, server.Tests)

	s.cursor = 3

	cmd, _ = s.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assertSignIn(t, accounts.PlexKey, cmd())
}

// TestSourcesToggle covers "i" putting the focused source in search or leaving it out.
//
// That includes the local files. The caller hears that the source list changed. A second "i" waits
// for the first, and a failed change is logged and keeps the source as it was.
func TestSourcesToggle(t *testing.T) {
	t.Parallel()

	s, _, admin, out := newTestState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))

	cmd, ok := s.Key(keymap.InSearch, "")
	require.True(t, ok)

	again, _ := s.Key(keymap.InSearch, "")
	assert.Nil(t, again, "a change in flight is not made twice")

	next := landed(t, s, cmd)
	require.NotNil(t, next)
	assert.Equal(t, view.SourcesChangedMsg{Switched: false}, next())

	src, _ := s.byKey(source.LocalKey)
	assert.False(t, src.InSearch)

	s.cursor = 3
	cmd, _ = s.Key(keymap.InSearch, "")
	landed(t, s, cmd)

	src, _ = s.byKey(accounts.PlexKey)
	assert.True(t, src.InSearch)
	assert.Equal(t, []string{"local=false", accounts.PlexKey + "=true"}, admin.Searched)

	admin.SearchErr = errWrite
	cmd, _ = s.Key(keymap.InSearch, "")

	assert.Nil(t, landed(t, s, cmd))

	src, _ = s.byKey(accounts.PlexKey)
	assert.True(t, src.InSearch, "a failed change keeps the source in search")
	assert.Contains(t, out.String(), "could not change the source search")
	assert.Empty(t, s.busy)
}

// TestSourcesRemove covers y and enter in the remove dialog removing the source, which leaves the
// list and the cards. The caller hears whether the active source changed. A failed removal is
// logged and keeps the source.
func TestSourcesRemove(t *testing.T) {
	t.Parallel()

	// tests lists each removal with the source active before it.
	tests := []struct {
		// name names the case.
		name string
		// confirm is the key that confirms.
		confirm string
		// active is the key of the active source.
		active string
		// switched is whether the active source changes.
		switched bool
	}{
		{name: "another source", confirm: keymap.Confirm, active: source.LocalKey, switched: false},
		{name: "the active source", confirm: keymap.Enter, active: accounts.PlexKey, switched: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, lineup, admin, _ := newTestState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))
			lineup.active = tt.active

			s.cursor = 3
			_, _ = s.Key(keymap.Remove, "")

			cmd, ok := s.Key(tt.confirm, "")
			require.True(t, ok)
			assert.Empty(t, s.removing, "the dialog closes")

			next := landed(t, s, cmd)
			require.NotNil(t, next)
			assert.Equal(t, view.SourcesChangedMsg{Switched: tt.switched}, next())
			assert.Equal(t, []string{accounts.PlexKey}, admin.Removed)

			_, ok = s.byKey(accounts.PlexKey)
			assert.False(t, ok)
			assert.Len(t, s.cards(), 3)
			assert.Equal(t, 2, s.cursor)
			assert.Equal(t, source.LocalKey, lineup.active)
		})
	}

	s, _, admin, out := newTestState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))
	admin.RemoveErr = errWrite

	s.cursor = 2
	_, _ = s.Key(keymap.Remove, "")

	busy, _ := s.Key(keymap.Confirm, "")
	require.NotNil(t, busy)

	_, _ = s.Key(keymap.Remove, "")
	assert.Empty(t, s.removing, "a source being removed is not asked about again")

	assert.Nil(t, landed(t, s, busy))

	_, ok := s.byKey(designtest.ServerKey)
	assert.True(t, ok, "a failed removal keeps the source")
	assert.Contains(t, out.String(), "could not remove the source")
}

// TestSourcesButtons covers the buttons of the cards:
//   - Edit asks the caller for the source's edit, even the local files.
//   - Remove opens the remove dialog.
//   - Sign in asks for the sign-in.
//   - Test tests the server.
//   - the local files take no other button.
func TestSourcesButtons(t *testing.T) {
	t.Parallel()

	server := &accounts.TestedServer{Err: nil, Tests: 0}
	s := testState(t, boardList(server))

	cmd, ok := s.Key(keymap.Edit, "")
	assert.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, view.OpenSettingsMsg{Section: view.SettingsLibrary}, cmd(), "the local files' Edit")
	assert.Nil(t, s.pressButton(box.RemoveCopy), "the local files cannot be removed")

	s.cursor = 2
	cmd = s.pressButton(editButtonCopy)
	require.NotNil(t, cmd)
	edit, ok := cmd().(ask.EditSourceMsg)
	require.True(t, ok)
	assert.Equal(t, designtest.ServerKey, edit.Source.Key)

	assert.Nil(t, s.pressButton(box.RemoveCopy))
	assert.Equal(t, designtest.ServerKey, s.removing)

	s.removing = ""
	cmd = s.pressButton(caption.SignInCopy)
	require.NotNil(t, cmd)
	assertSignIn(t, designtest.ServerKey, cmd())

	landed(t, s, s.pressButton(caption.TestCopy))
	assert.Equal(t, 1, server.Tests)

	empty := testState(t, nil)
	assert.Nil(t, empty.pressButton(editButtonCopy))
}

// assertSignIn checks that a message requests the sign-in to the source with a key again, with the
// source's account.
//
// Parameters:
//   - t: the test.
//   - key: the source's key.
//   - msg: the message.
func assertSignIn(t *testing.T, key string, msg tea.Msg) {
	t.Helper()

	asked, ok := msg.(ask.SignInSourceMsg)
	require.True(t, ok, "%T asks for no sign-in", msg)
	assert.Equal(t, key, asked.Source.Key)
}
