// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// The fake stands in for the admin.
var _ youtubeAdder = (*designtest.YouTube[Source])(nil)

// newFakeYouTube returns an adder that finds the boards' yt-dlp with Deno, starts its sign-ins
// against a fresh fake Google, and adds the boards' YouTube source.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *designtest.YouTube[Source]: the adder.
func newFakeYouTube(t *testing.T) *designtest.YouTube[Source] {
	t.Helper()

	return designtest.NewYouTube(t, Source{
		Key: boardYouTubeKey, Name: youtubeDisplay, Kind: "youtube", Host: youtubeHost, InSearch: true,
		Status: StatusUnchecked,
	})
}

// youtubeFormBoard returns the Add YouTube dialog its board shows, through the keys and pastes a
// user would give it: yt-dlp checked, the Google account row checked with the client ID and
// secret typed in, the Browser cookies row unchecked, and the focus on the secret.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *youtubedialog.Dialog[Source]: the dialog.
func youtubeFormBoard(t *testing.T) *youtubedialog.Dialog[Source] {
	t.Helper()

	d := youtubedialog.New(testYouTubeDeps(t, newFakeYouTube(t), designtest.BoardNow), youtube.ModeGoogle)

	landOpen(t, d)

	d.Paste(designtest.BoardClientID)
	d.Key(keymap.NextFocus, "")
	d.Paste(designtest.BoardClientSecret)

	t.Cleanup(d.Release)

	return d
}

// youtubeCodeBoard returns the Add YouTube dialog its Google code board shows: the code waiting
// for approval with 29:41 left, and the focus on Copy link. The dialog counts the code down from
// the time Google gave it, by the wall clock, so the board's clock moves on to leave 29:41 and
// half a second, which the countdown shows whole.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *youtubedialog.Dialog[Source]: the dialog.
func youtubeCodeBoard(t *testing.T) *youtubedialog.Dialog[Source] {
	t.Helper()

	adder := newFakeYouTube(t)
	adder.Hold = true

	at := designtest.BoardNow()
	d := youtubedialog.New(testYouTubeDeps(t, adder, func() time.Time { return at }), youtube.ModeGoogle)
	d.Paste(designtest.BoardClientID)
	d.Key(keymap.NextFocus, "")
	d.Paste(designtest.BoardClientSecret)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)

	at = at.Add(designtest.GoogleCodeLife - designtest.BoardGoogleLeft - time.Second/2)
	require.Contains(t, drawnDialog(t, d), "expires in 29:41")

	t.Cleanup(d.Release)

	return d
}

// testYouTubeDeps returns the YouTube dialogs' dependencies over adder, with their calls run at once
// and the countdown counted by now.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//   - now: the clock.
//
// Returns:
//   - youtubedialog.Deps[Source]: the dependencies.
func testYouTubeDeps(t *testing.T, adder youtubeAdder, now func() time.Time) youtubedialog.Deps[Source] {
	t.Helper()

	return youtubedialog.Deps[Source]{Parent: t.Context(), Adder: adder, Editor: adder, Run: testRun(t), Now: now}
}

// addYouTube records a YouTube account in a fresh session, beside a Subsonic one, as gofi
// source add youtube does.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *session.Session: the session.
func addYouTube(t *testing.T) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	for _, acct := range []accounts.Account{
		{Kind: accounts.KindYouTube, Name: "youtube", URL: youtube.Home, InSearch: true},
	} {
		_, err = accounts.Add(t.Context(), sess.Store, nil, &acct, nil)
		require.NoError(t, err)
	}

	return sess
}

// youtubeDB opens a fresh session's database, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func youtubeDB(t *testing.T) *store.Store {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	return sess.Store
}

// noYtdlp finds no yt-dlp, as on a system without it.
func noYtdlp() (*ytdlp.Runner, error) {
	return nil, ytdlp.ErrNoYtdlp
}

// anyYtdlp finds a yt-dlp that the tests never run, since they ask nothing of it.
func anyYtdlp() (*ytdlp.Runner, error) {
	return nil, nil //nolint:nilnil // A source built on no runner runs nothing, which these tests need.
}
