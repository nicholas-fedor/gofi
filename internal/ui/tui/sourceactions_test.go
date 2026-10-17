// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Failures of the admin and the servers in the tests.
var (
	// errWrite is a failed write.
	errWrite = errors.New("disk full")
	// errUnreachable is a server that could not be reached.
	errUnreachable = errors.New("connection refused")
)

// landed runs a command of the view and hands the message it delivers back to the view.
func landed(t *testing.T, s *sourcesState, cmd tea.Cmd) tea.Cmd {
	t.Helper()

	require.NotNil(t, cmd)

	next, ok := s.update(cmd())
	require.True(t, ok)

	return next
}

// TestSourcesTest covers t testing the focused server and setting its status from the
// outcome, checking while the test runs, and a second t waiting for the first. A server that
// could not be built gives back its reason without a request, and the local files are not
// tested.
func TestSourcesTest(t *testing.T) {
	t.Parallel()

	// tests lists each server and test outcome with the status it gives.
	tests := []struct {
		// err is what the server's test returns.
		err error
		// name names the case.
		name string
		// want is the status the outcome gives.
		want Status
		// cursor is the card of the server.
		cursor int
		// requests is how many requests the test sends.
		requests int
	}{
		{name: "connected", err: nil, cursor: 2, want: StatusConnected, requests: 1},
		{name: "unreachable", err: errUnreachable, cursor: 2, want: StatusOffline, requests: 1},
		{name: "refused", err: fmt.Errorf("log in: %w", sources.ErrSignIn), cursor: 1, want: StatusSignIn, requests: 1},
		{name: "not built", err: nil, cursor: 3, want: StatusSignIn, requests: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := &testedServer{err: tt.err, tests: 0}
			s, _, out := loggedSources(t, boardLineup(server))
			s.cursor = tt.cursor

			src, ok := s.focused()
			require.True(t, ok)

			cmd, taken := pressKey(s, testSourceKey)
			require.True(t, taken)
			require.NotNil(t, cmd)
			assert.Equal(t, checkingCopy, s.statusOf(&src).word)

			again, _ := pressKey(s, testSourceKey)
			assert.Nil(t, again, "a running test is not started twice")

			assert.Nil(t, landed(t, s, cmd))
			assert.Equal(t, tt.requests, server.tests)

			got, ok := s.lineup.byKey(src.Key)
			require.True(t, ok)
			assert.Equal(t, tt.want, got.Status)
			assert.NotEqual(t, checkingCopy, s.statusOf(&got).word)
			assert.Equal(t, tt.want != StatusConnected, out.Len() > 0, "failures are logged")
		})
	}

	s := testSources(t, boardLineup(&testedServer{err: nil, tests: 0}))

	cmd, ok := pressKey(s, testSourceKey)
	assert.True(t, ok)
	assert.Nil(t, cmd, "the local files are not tested")
	assert.Nil(t, s.testKey("nowhere:1"), "a source the set does not hold is not tested")
}

// TestSourcesTestBuiltServer covers t on a server built as at startup: the test asks the
// server itself, once, and its answer sets the status. A source with neither a server to ask
// nor a reason it could not be built is not tested.
func TestSourcesTestBuiltServer(t *testing.T) {
	t.Parallel()

	// tests lists each answer of the server with the status it gives.
	tests := []struct {
		// err is the server's answer.
		err error
		// name names the case.
		name string
		// want is the status the answer gives.
		want Status
	}{
		{name: "answers", err: nil, want: StatusConnected},
		{name: "unreachable", err: errUnreachable, want: StatusOffline},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			conn := connection(t, 3, boardServerName, accounts.KindSubsonic, true, nil)

			server, ok := conn.Server.(*sourcemocks.MockServer)
			require.True(t, ok)
			server.EXPECT().Describe(mock.Anything).Return("navidrome", tt.err).Once()

			s := testSources(t, []Source{serverSource(&conn)})

			cmd, taken := pressKey(s, testSourceKey)
			require.True(t, taken)
			landed(t, s, cmd)

			src, ok := s.focused()
			require.True(t, ok)
			assert.Equal(t, tt.want, src.Status)
		})
	}

	s := testSources(t, lineup(t, 1))

	cmd, ok := pressKey(s, testSourceKey)
	assert.True(t, ok)
	assert.Nil(t, cmd, "a searcher that cannot be asked is not tested")
	assert.Empty(t, s.testing)
}

// TestSourcesEnter covers enter pressing the focused card's button: Test tests a server, Sign
// in asks the model for the server's sign-in flow, and the local files have no button.
func TestSourcesEnter(t *testing.T) {
	t.Parallel()

	server := &testedServer{err: nil, tests: 0}
	s := testSources(t, boardLineup(server))

	cmd, ok := pressKey(s, keymap.Enter)
	assert.True(t, ok)
	assert.Nil(t, cmd)

	s.cursor = 1

	cmd, _ = pressKey(s, keymap.Enter)
	landed(t, s, cmd)
	assert.Equal(t, 1, server.tests)

	s.cursor = 3

	cmd, _ = pressKey(s, keymap.Enter)
	require.NotNil(t, cmd)
	assert.Equal(t, signin.AgainMsg{Key: boardPlexKey}, cmd())
}

// TestSourcesToggle covers i putting the focused source in search or leaving it out, the
// local files included, and telling the model the source list changed. A second i waits for
// the first, and a failed change is logged and keeps the source as it was.
func TestSourcesToggle(t *testing.T) {
	t.Parallel()

	s, admin, out := loggedSources(t, boardLineup(&testedServer{err: nil, tests: 0}))

	cmd, ok := pressKey(s, inSearchKey)
	require.True(t, ok)

	again, _ := pressKey(s, inSearchKey)
	assert.Nil(t, again, "a change in flight is not made twice")

	next := landed(t, s, cmd)
	require.NotNil(t, next)
	assert.Equal(t, sourcesChangedMsg{switched: false}, next())

	src, _ := s.lineup.byKey(sources.LocalKey)
	assert.False(t, src.InSearch)

	s.cursor = 3
	cmd, _ = pressKey(s, inSearchKey)
	landed(t, s, cmd)

	src, _ = s.lineup.byKey(boardPlexKey)
	assert.True(t, src.InSearch)
	assert.Equal(t, []string{"local=false", boardPlexKey + "=true"}, admin.searched)

	admin.searchErr = errWrite
	cmd, _ = pressKey(s, inSearchKey)

	assert.Nil(t, landed(t, s, cmd))

	src, _ = s.lineup.byKey(boardPlexKey)
	assert.True(t, src.InSearch, "a failed change keeps the source in search")
	assert.Contains(t, out.String(), "could not change the source search")
	assert.Empty(t, s.busy)
}

// TestSourcesRemove covers y and enter in the remove dialog removing the source: it leaves the
// list and the cards, the cursor stays on the list, and the model hears whether the active
// source changed. A failed removal is logged and keeps the source.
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
		{name: "another source", confirm: keymap.Confirm, active: sources.LocalKey, switched: false},
		{name: "the active source", confirm: keymap.Enter, active: boardPlexKey, switched: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, admin, _ := loggedSources(t, boardLineup(&testedServer{err: nil, tests: 0}))
			require.True(t, s.lineup.activate(tt.active))

			s.cursor = 3
			_, _ = pressKey(s, removeSourceKey)

			cmd, ok := pressKey(s, tt.confirm)
			require.True(t, ok)
			assert.Empty(t, s.removing, "the dialog closes")

			next := landed(t, s, cmd)
			require.NotNil(t, next)
			assert.Equal(t, sourcesChangedMsg{switched: tt.switched}, next())
			assert.Equal(t, []string{boardPlexKey}, admin.removed)

			_, ok = s.lineup.byKey(boardPlexKey)
			assert.False(t, ok)
			assert.Len(t, s.cards(), 3)
			assert.Equal(t, 2, s.cursor)

			active, _ := s.lineup.active()
			assert.Equal(t, sources.LocalKey, active.Key)
		})
	}

	s, admin, out := loggedSources(t, boardLineup(&testedServer{err: nil, tests: 0}))
	admin.removeErr = errWrite

	s.cursor = 2
	_, _ = pressKey(s, removeSourceKey)

	busy, _ := pressKey(s, keymap.Confirm)
	require.NotNil(t, busy)

	_, _ = pressKey(s, removeSourceKey)
	assert.Empty(t, s.removing, "a source being removed is not asked about again")

	assert.Nil(t, landed(t, s, busy))

	_, ok := s.lineup.byKey(designtest.ServerKey)
	assert.True(t, ok, "a failed removal keeps the source")
	assert.Contains(t, out.String(), "could not remove the source")
}

// TestSourcesButtons covers the buttons of the cards: Edit asks the model for the source's edit,
// the local files' too, as e does, Remove opens the remove dialog, Sign in asks for the sign-in,
// Test tests the server, and the local files take no other button.
func TestSourcesButtons(t *testing.T) {
	t.Parallel()

	server := &testedServer{err: nil, tests: 0}
	s := testSources(t, boardLineup(server))

	cmd, ok := pressKey(s, editSourceKey)
	assert.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, editSourceMsg{key: sources.LocalKey}, cmd(), "the local files' Edit")
	assert.Nil(t, s.pressButton(dialog.RemoveCopy), "the local files cannot be removed")

	s.cursor = 2
	cmd = s.pressButton(editButtonCopy)
	require.NotNil(t, cmd)
	assert.Equal(t, editSourceMsg{key: designtest.ServerKey}, cmd())

	assert.Nil(t, s.pressButton(dialog.RemoveCopy))
	assert.Equal(t, designtest.ServerKey, s.removing)

	s.removing = ""
	cmd = s.pressButton(signin.SignInCopy)
	require.NotNil(t, cmd)
	assert.Equal(t, signin.AgainMsg{Key: designtest.ServerKey}, cmd())

	landed(t, s, s.pressButton(signin.TestCopy))
	assert.Equal(t, 1, server.tests)

	empty := testSources(t, nil)
	assert.Nil(t, empty.pressButton(editButtonCopy))

	s.follow(boardPlexKey)
	assert.Equal(t, 3, s.cursor)

	s.follow("nowhere:1")
	assert.Equal(t, 3, s.cursor, "a key the sources do not hold leaves the cursor")
}
