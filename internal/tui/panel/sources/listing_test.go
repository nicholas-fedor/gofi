// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
)

// TestSourcesFocused covers the focused source and the list:
//   - the cursor is kept on the list as sources leave it.
//   - an empty list has no focused source.
//   - the sources the cards show.
func TestSourcesFocused(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))
	s.cursor = 9

	src, ok := s.focusedSource()
	require.True(t, ok)
	assert.Equal(t, accountstest.PlexKey, src.Key)
	assert.Equal(t, 3, s.cursor)

	empty := testState(t, nil)
	empty.cursor = 2

	_, ok = empty.focusedSource()
	assert.False(t, ok)
	assert.Zero(t, empty.cursor)

	_, ok = s.Focused()
	assert.False(t, ok, "no card is a row the shared keys act on")
	assert.Empty(t, s.Marked(nil), "the view shows no favorite's mark")
	assert.Nil(t, s.Art(layout.Rect{}), "the view shows no cover")
	assert.Equal(t, []string{Title}, s.Crumbs())
	assert.False(t, s.Typing())

	for _, key := range []string{keymap.Test, keymap.InSearch, keymap.Remove, "enter"} {
		cmd, taken := empty.Key(key, "")
		assert.True(t, taken)
		assert.Nil(t, cmd, "%s does nothing without sources", key)
	}

	assert.Empty(t, empty.removing)

	assert.Len(t, s.Sources(), 4)
	assert.Equal(t, 3, s.cursor)
}

// TestServer covers the address and user of a server's account as the board's admin reads them,
// and blanks for a key the details do not hold.
func TestServer(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	assert.Equal(t, serverAccount{URL: "https://jellyfin.home.lan", User: "nick", Method: ""}, s.details.servers[accountstest.JellyfinKey])
	assert.Equal(t, serverAccount{URL: "", User: "", Method: ""}, s.details.servers["nowhere:1"])
}

// TestPolling covers the copy of a folder gofi checks on a timer.
func TestPolling(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "checking every 15 min", sourcecard.Polling(15))
}

// TestLocalActivity covers what the local files are doing as the scans and the watch report it:
//   - a scan's progress.
//   - the watch's folders, its checks in whole minutes and a missing folder.
//   - Local handing back a copy of the folders.
func TestLocalActivity(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))
	folders := []source.WatchedFolder{{Root: "/mnt/nas/music", State: source.FolderMissing}}

	s.Scan(true, 62)
	assert.Equal(t, sourcecard.LocalActivity{
		Folders: nil, Percent: 62, Poll: 0, Scanning: true, Watching: false, Missing: false,
	}, s.Local())

	s.Scan(false, 100)
	s.Watch(&source.WatchStatus{Folders: folders, PollEvery: 15 * time.Minute, Watching: false, Missing: true})

	local := s.Local()
	assert.Equal(t, sourcecard.LocalActivity{
		Folders: folders, Percent: 100, Poll: 15, Scanning: false, Watching: false, Missing: true,
	}, local)

	local.Folders[0].Root = "/elsewhere"
	assert.Equal(t, "/mnt/nas/music", s.Local().Folders[0].Root, "Local hands back a copy")

	folders[0].Root = "/elsewhere"
	assert.Equal(t, "/mnt/nas/music", s.Local().Folders[0].Root, "Watch keeps a copy")
}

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

			assert.Equal(t, card.Card{
				Status: tt.status, Name: boardServerName, Kind: kindLabels[tt.kind], Details: tt.details,
				Stored: tt.stored, Buttons: []string{tt.button, editButtonCopy, box.RemoveCopy}, Focused: false,
			}, s.serverCard(&src))
		})
	}
}

// TestServerCardLinks covers the card of a server that needs signing in again, as its kind's
// declaration says it signs in. A kind that declares the link method reads not linked, whatever
// its name. A kind named plex that declares no link method reads sign in.
func TestServerCardLinks(t *testing.T) {
	t.Parallel()

	link := signin.Method{Name: signin.MethodLink, Label: "Link", Page: "", Redirect: "", Fields: nil}
	s, _ := boardState(t)
	s.deps.Declarer = accountstest.Declared{
		"approves":        {Name: "approves", Methods: []signin.Method{link}},
		accounts.KindPlex: {Name: accounts.KindPlex},
	}

	for kind, want := range map[string]sourcecard.Badge{
		"approves":        {Mark: style.GlyphSignIn, Word: sourcecard.NotLinkedCopy, Tone: theme.Warning},
		accounts.KindPlex: {Mark: style.GlyphSignIn, Word: sourcecard.SignInCopy, Tone: theme.Warning},
	} {
		src := sourcecard.Source{
			Test: nil, Err: source.ErrSignIn, Key: designtest.ServerKey, Name: boardServerName, Kind: kind,
			Label: "", Host: "", Status: source.StatusSignIn, InSearch: true, Local: false,
		}

		shown := s.serverCard(&src)
		assert.Equal(t, want, shown.Status, kind)
		assert.Equal(t, want.Word == sourcecard.NotLinkedCopy, shown.Details == "Not linked · in search", kind)
	}
}

// TestServerCardBeforeDetails covers a server's card before its details are read: its first row
// says only whether it is in search, and its second names no place for its credentials.
func TestServerCardBeforeDetails(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))
	cards := s.cards()

	require.Len(t, cards, 4)
	assert.True(t, cards[0].Focused)
	assert.Equal(t, "in search", cards[1].Details)
	assert.Empty(t, cards[1].Stored)
	assert.Equal(t, "Credentials", card.CredentialsLine(&cards[1]))
}

// TestLocalCard covers the local files' card. The folders, albums, watch and search are on the
// first row. The scan is its status, or ready when no scan runs. It keeps no credentials and
// has no button.
func TestLocalCard(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	src, ok := s.byKey(source.LocalKey)
	require.True(t, ok)

	assert.Equal(t, card.Card{
		Status: sourcecard.Badge{Mark: style.GlyphStatus, Word: "scanning 62%", Tone: theme.Accent}, Name: localName,
		Kind: sourcecard.FilesCopy, Details: "~/Music · /mnt/nas/music · 1,046 albums · watching for changes · in search",
		Stored: noCredentialsCopy, Buttons: []string{editButtonCopy}, Focused: false,
	}, s.localCard(&src))

	s.local = sourcecard.LocalActivity{Folders: nil, Percent: 0, Poll: 0, Scanning: false, Watching: false, Missing: false}
	s.details.folders = nil
	src.InSearch = false

	assert.Equal(t, card.Card{
		Status: sourcecard.Badge{Mark: style.GlyphStatus, Word: readyCopy, Tone: theme.Success}, Name: localName,
		Kind: sourcecard.FilesCopy, Details: "1,046 albums · not in search", Stored: noCredentialsCopy, Buttons: []string{editButtonCopy},
		Focused: false,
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
			assert.Equal(t, tt.details, shown.Details)
			assert.Equal(t, tt.status, shown.Status)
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
