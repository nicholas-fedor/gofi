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
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
)

// keptIn returns how a card shows a store that keeps credentials.
//
// Parameters:
//   - backend: the secrets.backend setting.
//
// Returns:
//   - card.Part: the store's name, brighter than the word none.
func keptIn(backend string) card.Part {
	return card.Part{Text: sourcecard.BackendName(backend), Tone: theme.TextMuted}
}

// TestServerCard covers what a server's card shows in each status:
//   - the address, user, albums, and search on the first row.
//   - the status word and its color.
//   - where its credentials are kept.
//   - its buttons, which are Test or Sign in and then Edit and Remove.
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
		stored card.Part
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
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keptIn(secrets.BackendKeyring), button: caption.TestCopy,
			status: sourcecard.Badge{Mark: style.GlyphStatus, Word: connectedCopy, Tone: theme.Success},
		},
		{
			name: "not checked", kind: accounts.KindJellyfin, state: source.StatusUnchecked,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keptIn(secrets.BackendKeyring), button: caption.TestCopy,
			status: sourcecard.Badge{Mark: style.GlyphStatus, Word: notCheckedCopy, Tone: theme.TextDim},
		},
		{
			name: "offline", kind: accounts.KindSubsonic, state: source.StatusOffline, err: errUnreachable,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keptIn(secrets.BackendKeyring), button: caption.TestCopy,
			status: sourcecard.Badge{Mark: style.GlyphFailed, Word: sourcecard.OfflineCopy, Tone: theme.Error},
		},
		{
			name: "sign in", kind: accounts.KindJellyfin, state: source.StatusSignIn, err: source.ErrSignIn,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keptIn(secrets.BackendKeyring),
			button: caption.SignInCopy, status: sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.SignInCopy, Tone: theme.Warning},
		},
		{
			name: "plex not linked", kind: accounts.KindPlex, state: source.StatusSignIn,
			err:     fmt.Errorf("%w: %w", source.ErrSignIn, secrets.ErrNotFound),
			details: "Not linked · in search", stored: noCredentials(), button: caption.SignInCopy,
			status: sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.NotLinkedCopy, Tone: theme.Warning},
		},
		{
			// The card says it in its own words, with no word of the error's.
			name: "plex signed out", kind: accounts.KindPlex, state: source.StatusSignIn,
			err:     fmt.Errorf("den: %w", tv.ErrSignedOut),
			details: "Not linked · in search", stored: keptIn(secrets.BackendKeyring), button: caption.SignInCopy,
			status: sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.NotLinkedCopy, Tone: theme.Warning},
		},
		{
			name: "keyring out of reach", kind: accounts.KindJellyfin,
			state:   source.StatusSignIn,
			err:     fmt.Errorf("open secrets: %w", secrets.ErrUnavailable),
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keptIn(secrets.BackendKeyring),
			button: caption.SignInCopy, status: sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.SignInCopy, Tone: theme.Warning},
		},
		{
			name: "testing", kind: accounts.KindSubsonic, state: source.StatusOffline, testing: true,
			details: "https://music.home.lan · nick · 2,104 albums · in search", stored: keptIn(secrets.BackendKeyring), button: caption.TestCopy,
			status: sourcecard.Badge{Mark: style.GlyphLoading, Word: sourcecard.CheckingCopy, Tone: theme.Accent},
		},
	}

	// The labels the drivers declare.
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

// TestServerCardLinks covers the card of a server that needs signing in again. A kind that declares
// the link method reads not linked, whatever its name. A kind named plex that declares no link
// method reads sign in.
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

// TestServerCardBeforeDetails covers a server's card before its details are read. Its first row
// says only whether it is in search, and its second gives no place for its credentials.
func TestServerCardBeforeDetails(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))
	cards := s.cards()

	require.Len(t, cards, 4)
	assert.True(t, cards[0].Focused)
	assert.Equal(t, "in search", cards[1].Details)
	assert.Empty(t, cards[1].Stored.Text)
	assert.Equal(t, "Credentials", card.CredentialsLine(&cards[1]))
}

// TestLocalCard covers the local files' card. The folders, albums, watch, and search are on the
// first row. The scan is its status, or ready when no scan runs, and it has neither credentials nor
// a button.
func TestLocalCard(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	src, ok := s.byKey(source.LocalKey)
	require.True(t, ok)

	shown := s.localCard(&src)
	shown.Details = designtest.Slashes(shown.Details)

	assert.Equal(t, card.Card{
		Status: sourcecard.Badge{Mark: style.GlyphStatus, Word: "scanning 62%", Tone: theme.Accent}, Name: localName,
		Kind: sourcecard.FilesCopy, Details: "~/Music · /mnt/nas/music · 1,046 albums · watching for changes · in search",
		Stored: noCredentials(), Buttons: []string{editButtonCopy}, Focused: false,
	}, shown)

	s.local = sourcecard.LocalActivity{Folders: nil, Percent: 0, Poll: 0, Scanning: false, Watching: false, Missing: false}
	s.details.folders = nil
	src.InSearch = false

	assert.Equal(t, card.Card{
		Status: sourcecard.Badge{Mark: style.GlyphStatus, Word: readyCopy, Tone: theme.Success}, Name: localName,
		Kind: sourcecard.FilesCopy, Details: "1,046 albums · not in search", Stored: noCredentials(), Buttons: []string{editButtonCopy},
		Focused: false,
	}, s.localCard(&src))
}

// TestLocalCardStates covers the Local card in each state of the scan and the watch:
//   - watching every folder.
//   - checking one on a timer.
//   - a folder missing.
//   - watching off.
//   - a scan running, whose percentage replaces the status in the accent.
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
			assert.Equal(t, tt.details, designtest.Slashes(shown.Details))
			assert.Equal(t, tt.status, shown.Status)
		})
	}
}

// TestCardCopy covers the names the cards give each kind of source and each place credentials are
// kept, with unknown ones shown as they are.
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

// soundcloudSource returns the SoundCloud source of the SoundCloud card board, connected and in
// search. Its tests go to test, and it has no test when test is nil.
//
// Parameters:
//   - test: tests the source, or is nil.
//
// Returns:
//   - sourcecard.Source: the source.
func soundcloudSource(test func(ctx context.Context) (source.Tested, error)) sourcecard.Source {
	return sourcecard.Source{
		Test: test, Err: nil, Key: accountstest.SoundCloudKey, Name: "SoundCloud",
		Kind: accounts.KindSoundCloud, Label: "SoundCloud", Host: "soundcloud.com", Status: source.StatusConnected, InSearch: true, Local: false,
	}
}

// TestSoundCloudCards covers the card of a SoundCloud source:
//   - the title names SoundCloud as its kind.
//   - the details read the host, the user, and the playlists its last test counted.
//   - before a test, the details fall back on the account's user and the listing's count.
//   - the credentials live where the settings say, unless the store lost them.
//   - Test, Sign in, Edit, and Remove follow.
func TestSoundCloudCards(t *testing.T) {
	t.Parallel()

	s, lineup := boardState(t)
	lineup.list = append(lineup.list, soundcloudSource(nil))
	s.details.servers[accountstest.SoundCloudKey] = serverAccount{URL: "https://soundcloud.com", User: "nick", Method: ""}
	s.summaries[accountstest.SoundCloudKey] = source.Tested{Limits: nil, User: "nick", Playlists: accountstest.SoundCloudPlaylists, Counted: true}

	src, ok := s.byKey(accountstest.SoundCloudKey)
	require.True(t, ok)

	shown := s.soundcloudCard(&src)
	assert.Equal(t, "SoundCloud", shown.Kind)
	assert.Equal(t, "soundcloud.com · nick · 6 playlists · in search", shown.Details)
	assert.Equal(t, keptIn(secrets.BackendKeyring), shown.Stored)
	assert.Equal(t, []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy}, shown.Buttons)

	delete(s.summaries, accountstest.SoundCloudKey)
	assert.Equal(t, "soundcloud.com · nick · in search", s.soundcloudCard(&src).Details, "nothing counted yet")

	lineup.playlists[accountstest.SoundCloudKey] = 4
	assert.Equal(t, "soundcloud.com · nick · 4 playlists · in search", s.soundcloudCard(&src).Details)

	src.Err = fmt.Errorf("%w: %w", source.ErrSignIn, secrets.ErrNotFound)
	assert.Equal(t, noCredentials(), s.soundcloudCard(&src).Stored)

	cards := s.cards()
	assert.Equal(t, "SoundCloud", cards[len(cards)-1].Kind, "the cards list SoundCloud's own card")
}

// TestSoundCloudTest covers testing a SoundCloud source. The test reads the account's summary,
// whose username and count the card shows from then on. A failed test keeps the summary it had.
func TestSoundCloudTest(t *testing.T) {
	t.Parallel()

	server := &accountstest.SummarizingServer{
		Err: nil, Tests: 0, Account: source.Tested{Limits: nil, User: "sarah", Playlists: 1, Counted: true},
		Summaries: 0,
	}
	src := soundcloudSource(server.Test)

	s, lineup, _, _ := newTestState(t, []sourcecard.Source{src})

	msg, ok := s.test(accountstest.SoundCloudKey)().(testedMsg)
	require.True(t, ok)
	s.landTest(&msg)

	assert.Equal(t, 1, server.Summaries)
	assert.Zero(t, server.Tests, "the summary is the test")
	assert.Equal(t, "soundcloud.com · sarah · 1 playlist · in search", s.soundcloudCard(&src).Details)

	server.Err = source.ErrSignIn
	msg, _ = s.test(accountstest.SoundCloudKey)().(testedMsg)
	s.landTest(&msg)
	assert.Equal(t, source.Tested{Limits: nil, User: "sarah", Playlists: 1, Counted: true}, s.summaries[accountstest.SoundCloudKey])

	other := soundcloudSource(nil)
	other.Key, other.Name = "soundcloud:7", "Other"
	lineup.list = append(lineup.list, other)
	s.landRemoval(&removedMsg{err: nil, key: accountstest.SoundCloudKey})
	assert.NotContains(t, s.summaries, accountstest.SoundCloudKey, "a removed source's summary goes")
}

// TestYouTubeCards covers the cards of YouTube sources for each kind of sign-in to the account. A
// card shows:
//   - the host.
//   - the way.
//   - a Google account turned off whose client and token the source keeps.
//   - the playlists once counted, for a source with an account.
//   - whether the source is in search.
//
// The credentials show where the settings keep them whenever the source keeps a Google account, on
// or off, unless the store has lost them. Sign in follows Test only while the Google account is on,
// beside browser cookies too, and Edit and Remove end every card.
func TestYouTubeCards(t *testing.T) {
	t.Parallel()

	brave := &browsers.Cookies{Browser: "brave", Profile: ""}

	tests := []struct {
		login   youtubelogin.Login
		err     error
		name    string
		backend string
		details string
		stored  card.Part
		buttons []string
		known   bool
		kept    bool
	}{
		{
			name: "google", known: true, kept: true, login: youtubelogin.Login{Channel: "nick", Google: true},
			details: "youtube.com · Google account · nick · 14 playlists · in search", stored: keptIn(secrets.BackendKeyring),
			buttons: []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "google without its credentials", known: true, kept: true, login: youtubelogin.Login{Google: true},
			err:     fmt.Errorf("%w: %w", source.ErrSignIn, secrets.ErrNotFound),
			details: "youtube.com · Google account · 14 playlists · in search", stored: noCredentials(),
			buttons: []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "both", known: true, kept: true, login: youtubelogin.Login{Cookies: brave, Channel: "nick", Google: true},
			details: "youtube.com · cookies from Brave · Google account · nick · 14 playlists · in search",
			stored:  keptIn(secrets.BackendKeyring), buttons: []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "google kept off with cookies", known: true, kept: true, login: youtubelogin.Login{Cookies: brave},
			details: "youtube.com · cookies from Brave · Google account off · 14 playlists · in search",
			stored:  keptIn(secrets.BackendKeyring), buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "google kept off alone", known: true, kept: true, backend: secrets.BackendFile, login: youtubelogin.Login{},
			details: "youtube.com · Google account off · in search", stored: keptIn(secrets.BackendFile),
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "google forgotten with cookies", known: true, kept: false, login: youtubelogin.Login{Cookies: brave},
			details: "youtube.com · cookies from Brave · 14 playlists · in search", stored: noCredentials(),
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "cookies", known: true,
			login:   youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "chrome", Profile: "Profile 1"}, Google: false},
			details: "youtube.com · cookies from Chrome (Profile 1) · 14 playlists · in search", stored: noCredentials(),
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "no account", known: true, login: youtubelogin.Login{},
			details: "youtube.com · no account · in search", stored: noCredentials(),
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "not read yet", known: false, details: "youtube.com · 14 playlists · in search", stored: noCredentials(),
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, lineup, _, _ := newTestState(t, []sourcecard.Source{{
				Test: nil, Err: tt.err, Key: accountstest.YouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube",
				Host: "youtube.com", Status: source.StatusConnected, InSearch: true, Local: false,
			}})
			lineup.playlists[accountstest.YouTubeKey] = accountstest.YouTubePlaylists
			s.details.backend = secrets.BackendKeyring
			s.details.googles = map[string]bool{accountstest.YouTubeKey: tt.kept}

			if tt.backend != "" {
				s.details.backend = tt.backend
			}

			if tt.known {
				s.details.logins = map[string]youtubelogin.Login{accountstest.YouTubeKey: tt.login}
			}

			shown := s.cards()[0]
			assert.Equal(t, "YouTube", shown.Kind)
			assert.Equal(t, tt.details, designtest.Slashes(shown.Details))
			assert.Equal(t, tt.stored, shown.Stored)
			assert.Equal(t, tt.buttons, shown.Buttons)
			src, ok := s.byKey(accountstest.YouTubeKey)
			require.True(t, ok)
			assert.Equal(t, tt.login.Google, s.signsIn(&src), "enter signs in only while Google is on")
		})
	}
}
