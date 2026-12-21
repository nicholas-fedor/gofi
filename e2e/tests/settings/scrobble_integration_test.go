// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package settings_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/listenbrainztest"
	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

// Scrobbling fixtures.
const (
	// lastfmAuthPage is the page where a user allows gofi on Last.fm.
	lastfmAuthPage = "https://www.last.fm/api/auth/"
	// scrobbleToken is the ListenBrainz token, distinctive so the test can look for it.
	scrobbleToken = "lb-e2e-token-SECRET-7f3a"
	// listenTimeout covers the 30 s a 40 s track plays before it counts, and the submission.
	listenTimeout = time.Minute
)

// TestScrobbleListenBrainz covers a play through the real binary:
//   - "gofi scrobble listenbrainz login" links a fake ListenBrainz with its token in the
//     secrets file.
//   - gofi asks for the file's passphrase at start because a service is linked.
//   - playing a 40 s track reports it as playing now at once. Once 30 s of it played, it is
//     reported as a listen at the time it started.
//   - the Now playing view then marks the play sent to ListenBrainz, and leaves out Last.fm, which
//     is not linked.
//   - the token turns up nowhere in the data directory or the log.
//   - the status shows nothing queued.
func TestScrobbleListenBrainz(t *testing.T) {
	t.Parallel()

	fake := listenbrainztest.New(t, scrobbleToken, "nick")
	album := fixture.Album{Title: "Protection", Artist: "Massive Attack", Year: 1994, Plays: 0, Tracks: []fixture.Track{
		{Title: "Karmacoma", Length: 40 * time.Second},
	}}

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, []fixture.Album{album})
			if err != nil {
				return err
			}

			return setup.LinkListenBrainz(ctx, sb, scrobbleToken, suite.Passphrase)
		},
		Binary: suite.Binary, Passphrase: suite.Passphrase, Args: nil, Env: []string{e2eenv.ListenBrainzEnv + "=" + fake.URL()},
		Width: suite.FullWidth, Height: suite.FullHeight, Keep: true,
	})

	// The sandbox is kept after gofi quits, for the status and the files to be read then.
	sb := tui.Term().Sandbox()

	tui.WaitFor(t, "Protection", suite.StartTimeout)

	started := time.Now()

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Protection", suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Karmacoma playing", suite.ContainsAll("Now playing", "Karmacoma"), suite.ScreenTimeout)

	require.Eventually(t, func() bool { return len(fake.Submissions()) >= 1 }, suite.ScreenTimeout, 50*time.Millisecond,
		"playing now arrives as the track starts")
	assert.Equal(t, "playing_now", fake.Submissions()[0].Type)

	require.Eventually(t, func() bool { return len(fake.Submissions()) >= 2 }, listenTimeout, 100*time.Millisecond,
		"the listen arrives once 30 s played")

	listen := fake.Submissions()[1]
	require.Equal(t, "single", listen.Type)
	require.Len(t, listen.Listens, 1)
	assert.Equal(t, "Massive Attack", listen.Listens[0].Artist)
	assert.Equal(t, "Karmacoma", listen.Listens[0].Title)
	assert.Equal(t, "Protection", listen.Listens[0].Album)
	assert.Equal(t, "gofi", listen.Listens[0].Player)
	assert.InDelta(t, started.Unix(), listen.Listens[0].At, 5, "the listen keeps when it started")
	assert.Len(t, fake.Submissions(), 2, "one play is one listen")

	tui.Press("o")
	tui.WaitForFunc(t, "the listen marked sent", suite.ContainsAll("gofi › Now playing", "Scrobble    ✓ ListenBrainz"),
		suite.ScreenTimeout)
	assert.False(t, terminal.Contains(tui.Term().Screen(), "Last.fm"), "Last.fm is not linked")

	tui.Close()

	out, err := sb.Run(t.Context(), "", "scrobble", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "listenbrainz  linked as nick")
	assert.Contains(t, out, "0 queued")

	for _, dir := range []string{sb.Data, sb.State} {
		require.NoError(t, filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil || entry.IsDir() {
				return walkErr
			}

			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.NotContains(t, string(data), scrobbleToken, "the token is in %s", path)

			return nil
		}))
	}

	leaks, err := sb.Leaks(scrobbleToken, suite.Passphrase)
	require.NoError(t, err)
	assert.Empty(t, leaks, "the token reaches no file of the sandbox, the caches and the config among them")
}

// TestScrobbleLastfm covers Last.fm through the real binary.
//
// "gofi scrobble lastfm login" shows the authorization page, whose address must include the API
// key. It links the fake once the fake allows the token.
//
// Then playing a track reports it as playing now with the session key. After the login and after
// the play, the files of the sandbox are free of the API key, the shared secret, the session key,
// the authorization page, and the passphrase. The log at the debug level is among those files.
func TestScrobbleLastfm(t *testing.T) {
	t.Parallel()

	fake := lastfmtest.New(t, lastfmtest.E2EAccount())
	fake.AllowAll()

	album := fixture.Album{Title: "Protection", Artist: "Massive Attack", Year: 1994, Plays: 0, Tracks: []fixture.Track{
		{Title: "Karmacoma", Length: 40 * time.Second},
	}}
	secrets := []string{lastfmtest.Key, lastfmtest.Secret, lastfmtest.Session, lastfmAuthPage, suite.Passphrase}

	var login string

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, []fixture.Album{album})
			if err != nil {
				return err
			}

			login, err = setup.LinkLastfm(ctx, sb, suite.Passphrase)
			if err != nil {
				return err
			}

			leaks, err := sb.Leaks(secrets...)
			if err != nil {
				return err
			}

			assert.Empty(t, leaks, "nothing leaks from the login")

			return nil
		},
		Binary: suite.Binary, Passphrase: suite.Passphrase, Args: nil, Env: []string{e2eenv.LastfmEnv + "=" + fake.URL()},
		Width: suite.FullWidth, Height: suite.FullHeight, Keep: true,
	})

	// The sandbox is kept after gofi quits, for its files to be read then.
	sb := tui.Term().Sandbox()

	assert.Contains(t, login, lastfmAuthPage+"?api_key="+lastfmtest.Key, "the user is shown the page")
	assert.Contains(t, login, "Linked Last.fm as "+lastfmtest.User)

	tui.WaitFor(t, "Protection", suite.StartTimeout)
	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Protection", suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Karmacoma playing", suite.ContainsAll("Now playing", "Karmacoma"), suite.ScreenTimeout)

	require.Eventually(t, func() bool { return len(fake.Playing()) >= 1 }, suite.ScreenTimeout, 50*time.Millisecond,
		"playing now reaches Last.fm as the track starts")
	assert.Equal(t, "Karmacoma", fake.Playing()[0].Track)

	tui.Close()

	leaks, err := sb.Leaks(secrets...)
	require.NoError(t, err)
	assert.Empty(t, leaks, "nothing leaks from the play")
}

// TestScrobbleServer covers a music server hearing of the plays of its own songs.
//
// scrobble.servers turns that on by default. Playing a 40 s song tells the server it plays now at
// once. Once 30 s of it played, the server counts it as played, at the time it started.
func TestScrobbleServer(t *testing.T) {
	t.Parallel()

	server := subsonictest.New([]fixture.Album{{
		Title: "Protection", Artist: "Massive Attack", Year: 1994, Plays: 0,
		Tracks: []fixture.Track{{Title: "Karmacoma", Length: 40 * time.Second}},
	}})
	t.Cleanup(server.Close)

	tui := suite.StartFull(t, suite.Passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", server, suite.Passphrase)
	})

	tui.Press("]")
	tui.WaitForFunc(t, "the server's albums", suite.ContainsAll("source Navidrome ▾", "Protection"), suite.ScreenTimeout)

	started := time.Now()

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Protection", suite.ScreenTimeout)
	tui.Press("enter")

	require.Eventually(t, func() bool { return len(server.Scrobbles()) >= 1 }, suite.ScreenTimeout, 50*time.Millisecond,
		"playing now arrives as the song starts")
	assert.False(t, server.Scrobbles()[0].Submission)

	require.Eventually(t, func() bool { return len(server.Scrobbles()) >= 2 }, listenTimeout, 100*time.Millisecond,
		"the play arrives once 30 s played")

	played := server.Scrobbles()[1]
	assert.True(t, played.Submission)
	assert.Equal(t, server.Scrobbles()[0].ID, played.ID)
	assert.WithinDuration(t, started, played.At, 5*time.Second, "the play keeps when it started")
}
