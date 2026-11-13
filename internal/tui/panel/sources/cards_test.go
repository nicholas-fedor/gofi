// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestServerCard covers what a server's card shows in each status:
//   - the address, user, albums and search on the first row.
//   - the status word and its color.
//   - where its credentials are kept.
//   - its buttons: Test or Sign in, then Edit and Remove.
//
// A Plex server that needs linking says so in place of its address. A server whose credentials
// are missing keeps none, and a server being tested shows checking.
func TestServerCard(t *testing.T) {
	t.Parallel()

	// tests lists each server with the card it gets.
	tests := []struct {
		// err is the server's connect error.
		err error
		// name names the case.
		name string
		// kind is the server's kind.
		kind string
		// details is the first row of the card.
		details string
		// stored is where the card says the credentials are kept.
		stored string
		// button is the card's first button, which Edit and Remove follow.
		button string
		// status is the card's status.
		status sourcecard.Badge
		// state is the server's status.
		state source.Status
		// testing is whether a test of the server is running.
		testing bool
	}{
		{
			name: "connected", kind: accounts.KindSubsonic, state: source.StatusConnected,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: sourcecard.BackendName(secrets.BackendKeyring), button: caption.TestCopy,
			status: sourcecard.Badge{Mark: style.GlyphStatus, Word: connectedCopy, Tone: theme.Success},
		},
		{
			name: "not checked", kind: accounts.KindJellyfin, state: source.StatusUnchecked,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: sourcecard.BackendName(secrets.BackendKeyring), button: caption.TestCopy,
			status: sourcecard.Badge{Mark: style.GlyphStatus, Word: notCheckedCopy, Tone: theme.TextDim},
		},
		{
			name: "offline", kind: accounts.KindSubsonic, state: source.StatusOffline, err: errUnreachable,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: sourcecard.BackendName(secrets.BackendKeyring), button: caption.TestCopy,
			status: sourcecard.Badge{Mark: style.GlyphFailed, Word: sourcecard.OfflineCopy, Tone: theme.Error},
		},
		{
			name: "sign in", kind: accounts.KindJellyfin, state: source.StatusSignIn, err: source.ErrSignIn,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: sourcecard.BackendName(secrets.BackendKeyring),
			button: caption.SignInCopy, status: sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.SignInCopy, Tone: theme.Warning},
		},
		{
			name: "plex not linked", kind: accounts.KindPlex, state: source.StatusSignIn,
			err:     fmt.Errorf("%w: %w", source.ErrSignIn, secrets.ErrNotFound),
			details: "Not linked · in search", stored: noCredentialsCopy, button: caption.SignInCopy,
			status: sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.NotLinkedCopy, Tone: theme.Warning},
		},
		{
			// The card says it in its own words, with no word of the error's.
			name: "plex signed out", kind: accounts.KindPlex, state: source.StatusSignIn,
			err:     fmt.Errorf("den: %w", tv.ErrSignedOut),
			details: "Not linked · in search", stored: sourcecard.BackendName(secrets.BackendKeyring), button: caption.SignInCopy,
			status: sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.NotLinkedCopy, Tone: theme.Warning},
		},
		{
			name: "keyring out of reach", kind: accounts.KindJellyfin,
			state:   source.StatusSignIn,
			err:     fmt.Errorf("open secrets: %w", secrets.ErrUnavailable),
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: sourcecard.BackendName(secrets.BackendKeyring),
			button: caption.SignInCopy, status: sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.SignInCopy, Tone: theme.Warning},
		},
		{
			name: "testing", kind: accounts.KindSubsonic, state: source.StatusOffline, testing: true,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: sourcecard.BackendName(secrets.BackendKeyring), button: caption.TestCopy,
			status: sourcecard.Badge{Mark: style.GlyphLoading, Word: sourcecard.CheckingCopy, Tone: theme.Accent},
		},
	}

	// The labels the drivers declare, as each source's connection carries its own.
	kindLabels := map[string]string{
		accounts.KindSubsonic: "Subsonic", accounts.KindJellyfin: "Jellyfin", accounts.KindPlex: "Plex",
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, _ := boardState(t)
			src := sourcecard.Source{
				Test: nil, Err: tt.err, Key: designtest.ServerKey, Name: boardServerName, Kind: tt.kind,
				Label: kindLabels[tt.kind], Host: "", Status: tt.state, InSearch: true, Local: false,
			}

			if tt.testing {
				s.testing[designtest.ServerKey] = struct{}{}
			}

			assert.Equal(t, card{
				status: tt.status, name: boardServerName, kind: kindLabels[tt.kind], details: tt.details,
				stored: tt.stored, buttons: []string{tt.button, editButtonCopy, box.RemoveCopy}, focused: false,
			}, s.serverCard(&src))
		})
	}
}

// TestServerCardBeforeDetails covers a server's card before its details are read: its first row
// says only whether it is in search, and its second names no place for its credentials.
func TestServerCardBeforeDetails(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))
	cards := s.cards()

	require.Len(t, cards, 4)
	assert.True(t, cards[0].focused)
	assert.Equal(t, "in search", cards[1].details)
	assert.Empty(t, cards[1].stored)
	assert.Equal(t, credentialsCopy, credentialsLine(&cards[1]))
}

// TestLocalCard covers the local files' card. The folders, albums, watch and search are on the
// first row. The scan is its status, or ready when no scan runs. It keeps no credentials and
// has no button.
func TestLocalCard(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	src, ok := s.byKey(source.LocalKey)
	require.True(t, ok)

	assert.Equal(t, card{
		status: sourcecard.Badge{Mark: style.GlyphStatus, Word: "scanning 62%", Tone: theme.Accent}, name: localName,
		kind: sourcecard.FilesCopy, details: "~/Music · /mnt/nas/music · 1,046 albums · watching for changes · in search",
		stored: noCredentialsCopy, buttons: []string{editButtonCopy}, focused: false,
	}, s.localCard(&src))

	s.local = sourcecard.LocalActivity{Folders: nil, Percent: 0, Poll: 0, Scanning: false, Watching: false, Missing: false}
	s.details.folders = nil
	src.InSearch = false

	assert.Equal(t, card{
		status: sourcecard.Badge{Mark: style.GlyphStatus, Word: readyCopy, Tone: theme.Success}, name: localName,
		kind: sourcecard.FilesCopy, details: "1,046 albums · not in search", stored: noCredentialsCopy, buttons: []string{editButtonCopy},
		focused: false,
	}, s.localCard(&src))
}

// TestLocalCardStates covers the Local card in each state of the scan and the watch:
//   - watching every folder.
//   - checking one on a timer.
//   - a folder missing.
//   - watching off.
//   - a scan running, whose percentage replaces the status in the accent, as the Sources board
//     draws it.
func TestLocalCardStates(t *testing.T) {
	t.Parallel()

	ready := sourcecard.Badge{Mark: style.GlyphStatus, Word: readyCopy, Tone: theme.Success}

	// tests lists each state with the card's details and status.
	tests := []struct {
		// name names the case.
		name string
		// details is the card's first row.
		details string
		// status is the card's status.
		status sourcecard.Badge
		// local is what the local files are doing.
		local sourcecard.LocalActivity
	}{
		{
			name: "watching", local: sourcecard.LocalActivity{Folders: nil, Percent: 0, Poll: 0, Scanning: false, Watching: true, Missing: false},
			details: "~/Music · 1,046 albums · watching for changes · in search", status: ready,
		},
		{
			name: "checking", local: sourcecard.LocalActivity{Folders: nil, Percent: 0, Poll: 15, Scanning: false, Watching: false, Missing: false},
			details: "~/Music · 1,046 albums · checking every 15 min · in search", status: ready,
		},
		{
			name: "watch off", local: sourcecard.LocalActivity{Folders: nil, Percent: 0, Poll: 0, Scanning: false, Watching: false, Missing: false},
			details: "~/Music · 1,046 albums · in search", status: ready,
		},
		{
			name: "missing", local: sourcecard.LocalActivity{Folders: nil, Percent: 0, Poll: 15, Scanning: false, Watching: false, Missing: true},
			details: "~/Music · 1,046 albums · folder missing · tracks kept · in search", status: ready,
		},
		{
			name: "scanning", local: sourcecard.LocalActivity{Folders: nil, Percent: 7, Poll: 5, Scanning: true, Watching: false, Missing: false},
			details: "~/Music · 1,046 albums · checking every 5 min · in search",
			status:  sourcecard.Badge{Mark: style.GlyphStatus, Word: "scanning 7%", Tone: theme.Accent},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, _ := boardState(t)
			s.details.folders = []string{filepath.Join(xdg.Home, "Music")}
			s.local = tt.local

			src, ok := s.byKey(source.LocalKey)
			require.True(t, ok)

			shown := s.localCard(&src)
			assert.Equal(t, tt.details, shown.details)
			assert.Equal(t, tt.status, shown.status)
		})
	}
}

// TestCardCopy covers the names the cards give each kind of source and each place credentials
// are kept, with unknown ones shown as they are.
func TestCardCopy(t *testing.T) {
	t.Parallel()

	board := boardList(nil)
	spotify := sourcecard.Source{Kind: "spotify", Label: ""}

	assert.Equal(t, []string{sourcecard.FilesCopy, "Jellyfin", "Subsonic", "Plex", "spotify"}, []string{
		board[0].KindName(), board[1].KindName(), board[2].KindName(), board[3].KindName(), spotify.KindName(),
	})
	assert.Equal(t, []string{sourcecard.BackendName(secrets.BackendKeyring), sourcecard.BackendName(secrets.BackendFile), "vault", ""}, []string{
		sourcecard.BackendName(secrets.BackendKeyring), sourcecard.BackendName(secrets.BackendFile), sourcecard.BackendName("vault"), sourcecard.BackendName(""),
	})
}

// TestBadge covers the status the Settings view shows for a source, as its card does: the scan
// for the local files, and a server's last call or its running test.
func TestBadge(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	list := s.Sources()

	assert.Equal(t, sourcecard.Badge{Mark: style.GlyphStatus, Word: "scanning 62%", Tone: theme.Accent}, s.Badge(&list[0]))
	assert.Equal(t, sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.NotLinkedCopy, Tone: theme.Warning}, s.Badge(&list[3]))

	s.testing[accountstest.JellyfinKey] = struct{}{}
	assert.Equal(t, sourcecard.Badge{Mark: style.GlyphLoading, Word: sourcecard.CheckingCopy, Tone: theme.Accent}, s.Badge(&list[1]))
	assert.Equal(t, "in search", list[1].SearchWord())
	assert.Equal(t, "not in search", list[3].SearchWord())
}

// soundcloudSource returns the SoundCloud source of the SoundCloud card board, connected and in
// search. Its tests go to test, and it has no test when test is nil.
func soundcloudSource(test func(ctx context.Context) (source.Tested, error)) sourcecard.Source {
	return sourcecard.Source{
		Test: test, Err: nil, Key: accountstest.SoundCloudKey, Name: "SoundCloud",
		Kind: accounts.KindSoundCloud, Label: "SoundCloud", Host: "soundcloud.com", Status: source.StatusConnected, InSearch: true, Local: false,
	}
}

// TestSoundCloudCards covers the card of a SoundCloud source:
//   - the title names SoundCloud as its kind.
//   - the details read the host, the user and the playlists its last test counted.
//   - before a test, the details fall back on the account's user and the listing's count.
//   - the credentials live where the settings say, unless the store lost them.
//   - Test, Sign in, Edit and Remove follow.
func TestSoundCloudCards(t *testing.T) {
	t.Parallel()

	s, lineup := boardState(t)
	lineup.list = append(lineup.list, soundcloudSource(nil))
	s.details.servers[accountstest.SoundCloudKey] = Server{URL: "https://soundcloud.com", User: "nick", Method: ""}
	s.summaries[accountstest.SoundCloudKey] = source.Tested{User: "nick", Playlists: accountstest.SoundCloudPlaylists, Counted: true}

	src, ok := s.byKey(accountstest.SoundCloudKey)
	require.True(t, ok)

	shown := s.soundcloudCard(&src)
	assert.Equal(t, "SoundCloud", shown.kind)
	assert.Equal(t, "soundcloud.com · nick · 6 playlists · in search", shown.details)
	assert.Equal(t, sourcecard.BackendName(secrets.BackendKeyring), shown.stored)
	assert.Equal(t, []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy}, shown.buttons)

	delete(s.summaries, accountstest.SoundCloudKey)
	assert.Equal(t, "soundcloud.com · nick · in search", s.soundcloudCard(&src).details, "nothing counted yet")

	lineup.playlists[accountstest.SoundCloudKey] = 4
	assert.Equal(t, "soundcloud.com · nick · 4 playlists · in search", s.soundcloudCard(&src).details)

	src.Err = fmt.Errorf("%w: %w", source.ErrSignIn, secrets.ErrNotFound)
	assert.Equal(t, noCredentialsCopy, s.soundcloudCard(&src).stored)

	cards := s.cards()
	assert.Equal(t, "SoundCloud", cards[len(cards)-1].kind, "the cards list SoundCloud's own card")
}

// TestSoundCloudTest covers testing a SoundCloud source. The test reads the account's summary,
// whose username and count the card shows from then on. A failed test keeps the summary it had.
func TestSoundCloudTest(t *testing.T) {
	t.Parallel()

	server := &accountstest.SummarizingServer{
		Err: nil, Tests: 0, Account: source.Tested{User: "sarah", Playlists: 1, Counted: true},
		Summaries: 0,
	}
	src := soundcloudSource(server.Test)

	s, lineup, _, _ := newTestState(t, []sourcecard.Source{src})

	msg, ok := s.Test(accountstest.SoundCloudKey)().(testedMsg)
	require.True(t, ok)
	s.landTest(&msg)

	assert.Equal(t, 1, server.Summaries)
	assert.Zero(t, server.Tests, "the summary is the test")
	assert.Equal(t, "soundcloud.com · sarah · 1 playlist · in search", s.soundcloudCard(&src).details)

	server.Err = source.ErrSignIn
	msg, _ = s.Test(accountstest.SoundCloudKey)().(testedMsg)
	s.landTest(&msg)
	assert.Equal(t, source.Tested{User: "sarah", Playlists: 1, Counted: true}, s.summaries[accountstest.SoundCloudKey])

	other := soundcloudSource(nil)
	other.Key, other.Name = "soundcloud:7", "Other"
	lineup.list = append(lineup.list, other)
	s.landRemoval(&removedMsg{err: nil, key: accountstest.SoundCloudKey})
	assert.NotContains(t, s.summaries, accountstest.SoundCloudKey, "a removed source's summary goes")
}
