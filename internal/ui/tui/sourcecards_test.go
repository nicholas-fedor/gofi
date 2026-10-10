// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestServerCard covers what a server's card shows in each status: the address, user, albums
// and search on the first row, the status word and its color, where its credentials are kept,
// and its button. A Plex server that needs linking says so in place of its address, a server
// whose credentials are missing keeps none, and a server being tested shows checking.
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
		// button is the card's button.
		button string
		// status is the card's status.
		status cardStatus
		// state is the server's status.
		state Status
		// testing is whether a test of the server is running.
		testing bool
	}{
		{
			name: "connected", kind: remote.KindSubsonic, state: StatusConnected,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keyringCopy, button: testCopy,
			status: cardStatus{mark: glyphStatus, word: connectedCopy, tone: theme.Success},
		},
		{
			name: "not checked", kind: remote.KindJellyfin, state: StatusUnchecked,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keyringCopy, button: testCopy,
			status: cardStatus{mark: glyphStatus, word: notCheckedCopy, tone: theme.TextDim},
		},
		{
			name: "offline", kind: remote.KindSubsonic, state: StatusOffline, err: errUnreachable,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keyringCopy, button: testCopy,
			status: cardStatus{mark: glyphFailed, word: offlineCopy, tone: theme.Error},
		},
		{
			name: "sign in", kind: remote.KindJellyfin, state: StatusSignIn, err: remote.ErrSignIn,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keyringCopy,
			button: signInButtonCopy, status: cardStatus{mark: glyphSignIn, word: signInCopy, tone: theme.Warning},
		},
		{
			name: "plex not linked", kind: remote.KindPlex, state: StatusSignIn,
			err:     fmt.Errorf("%w: %w", remote.ErrSignIn, secrets.ErrNotFound),
			details: "Not linked · in search", stored: noCredentialsCopy, button: signInButtonCopy,
			status: cardStatus{mark: glyphSignIn, word: notLinkedCopy, tone: theme.Warning},
		},
		{
			// The card says it in its own words, with no word of the error's.
			name: "plex signed out", kind: remote.KindPlex, state: statusOf(fmt.Errorf("den: %w", remote.ErrSignedOut)),
			err:     fmt.Errorf("den: %w", remote.ErrSignedOut),
			details: "Not linked · in search", stored: keyringCopy, button: signInButtonCopy,
			status: cardStatus{mark: glyphSignIn, word: notLinkedCopy, tone: theme.Warning},
		},
		{
			name: "keyring out of reach", kind: remote.KindJellyfin,
			state:   statusOf(fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)),
			err:     fmt.Errorf("open secrets: %w", secrets.ErrUnavailable),
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keyringCopy,
			button: signInButtonCopy, status: cardStatus{mark: glyphSignIn, word: signInCopy, tone: theme.Warning},
		},
		{
			name: "testing", kind: remote.KindSubsonic, state: StatusOffline, testing: true,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keyringCopy, button: testCopy,
			status: cardStatus{mark: glyphLoading, word: checkingCopy, tone: theme.Accent},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := boardSources(t)
			src := Source{
				Browser: nil, Searcher: nil, Err: tt.err, Key: boardServerKey, Name: boardServerName, Kind: tt.kind,
				Status: tt.state, InSearch: true,
			}

			if tt.testing {
				s.testing[boardServerKey] = struct{}{}
			}

			assert.Equal(t, sourceCard{
				status: tt.status, name: boardServerName, kind: kindCopy(tt.kind), details: tt.details,
				stored: tt.stored, button: tt.button, focused: false,
			}, s.serverCard(&src))
		})
	}
}

// TestServerCardBeforeDetails covers a server's card before its details are read: its first row
// says only whether it is in search, and its second names no place for its credentials.
func TestServerCardBeforeDetails(t *testing.T) {
	t.Parallel()

	s := testSources(t, boardLineup(&testedServer{err: nil, tests: 0}))
	cards := s.cards()

	require.Len(t, cards, 4)
	assert.True(t, cards[0].focused)
	assert.Equal(t, inSearchCopy, cards[1].details)
	assert.Empty(t, cards[1].stored)
	assert.Equal(t, credentialsCopy, credentialsLine(&cards[1]))
}

// TestLocalCard covers the local files' card: the folders, albums, watch and search on the
// first row, and the scan as its status, or ready when no scan runs. It keeps no credentials
// and has no button.
func TestLocalCard(t *testing.T) {
	t.Parallel()

	s := boardSources(t)
	src, ok := s.lineup.byKey(local.Name)
	require.True(t, ok)

	assert.Equal(t, sourceCard{
		status: cardStatus{mark: glyphStatus, word: "scanning 62%", tone: theme.Accent}, name: localName,
		kind: filesCopy, details: "~/Music · /mnt/nas/music · 1,046 albums · watching for changes · in search",
		stored: noCredentialsCopy, button: "", focused: false,
	}, s.localCard(&src))

	s.local = localActivity{percent: 0, scanning: false, watching: false}
	s.details.folders = nil
	src.InSearch = false

	assert.Equal(t, sourceCard{
		status: cardStatus{mark: glyphStatus, word: readyCopy, tone: theme.Success}, name: localName,
		kind: filesCopy, details: "1,046 albums · not in search", stored: noCredentialsCopy, button: "",
		focused: false,
	}, s.localCard(&src))
}

// TestHomeShort covers folders in the home directory gaining a tilde, and other folders, and
// folders that only start with the home directory's name, staying as they are.
func TestHomeShort(t *testing.T) {
	t.Parallel()

	// tests lists each path with how the card shows it.
	tests := []struct {
		// path is the folder.
		path string
		// want is how the card shows it.
		want string
	}{
		{path: xdg.Home, want: "~"},
		{path: filepath.Join(xdg.Home, "Music", "Jazz"), want: "~/Music/Jazz"},
		{path: xdg.Home + "-music", want: xdg.Home + "-music"},
		{path: "/mnt/nas/music", want: "/mnt/nas/music"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, homeShort(tt.path))
		})
	}
}

// TestCardCopy covers the names the cards give each kind of source and each place credentials
// are kept, with unknown ones shown as they are.
func TestCardCopy(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{filesCopy, "Subsonic", "Jellyfin", "Plex", "spotify"}, []string{
		kindCopy(local.Name), kindCopy(remote.KindSubsonic), kindCopy(remote.KindJellyfin), kindCopy(remote.KindPlex),
		kindCopy("spotify"),
	})
	assert.Equal(t, []string{keyringCopy, encryptedFileCopy, "vault", ""}, []string{
		backendCopy(keyringBackend), backendCopy(fileBackend), backendCopy("vault"), backendCopy(""),
	})
}
