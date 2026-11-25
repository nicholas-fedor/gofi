// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
)

// newFakeYouTube returns an adder that finds the boards' yt-dlp with Deno and adds the boards'
// YouTube source. It starts its sign-ins against a fresh fake Google.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountstest.YouTube: the adder.
func newFakeYouTube(t *testing.T) *accountstest.YouTube {
	t.Helper()

	return accountstest.NewYouTube(t, &source.Connection{
		Key: boardYouTubeKey, Name: "YouTube", Kind: "youtube", Label: "YouTube", Host: youtubeHost, InSearch: true,
		Status: source.StatusUnchecked,
	})
}

// youtubeFormBoard returns the Add YouTube dialog its board shows, through the keys and pastes a
// user would give it. yt-dlp is checked. The Google account row is checked, with the client ID and
// secret typed in. The Browser cookies row is unchecked. The focus is on the secret.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func youtubeFormBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	d := accountdialog.New(testYouTubeDeps(t, newFakeYouTube(t), library.BoardNow), kind.YouTube())
	landOpen(t, d)
	typeGoogleClient(d)

	t.Cleanup(d.Release)

	return d
}

// youtubeCodeBoard returns the Add YouTube dialog its Google code board shows. The code waits for
// approval with 29:41 left, and the focus is on Copy link. The dialog counts the code down by the
// wall clock from the time Google gave it. So the board's clock moves on to leave 29:41 and half a
// second, which the countdown shows whole.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountdialog.Dialog: the dialog.
func youtubeCodeBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	adder := newFakeYouTube(t)
	adder.Hold = true

	at := library.BoardNow()
	d := accountdialog.New(testYouTubeDeps(t, adder, func() time.Time { return at }), kind.YouTube())
	typeGoogleClient(d)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)

	at = at.Add(accountstest.GoogleCodeLife - accountstest.BoardGoogleLeft - time.Second/2)
	require.Contains(t, drawnDialog(t, d), "expires in 29:41")

	t.Cleanup(d.Release)

	return d
}

// typeGoogleClient checks the Google account row of an Add YouTube dialog that opened on the
// Browser cookies row. It types the boards' client ID and secret into its fields, leaving the focus
// on the secret.
//
// Parameters:
//   - d: the dialog.
func typeGoogleClient(d *accountdialog.Dialog) {
	d.Key(keymap.NextFocus, "")
	d.Key(keymap.Space, " ")
	d.Key(keymap.NextFocus, "")
	d.Paste(accountstest.BoardClientID)
	d.Key(keymap.NextFocus, "")
	d.Paste(accountstest.BoardClientSecret)
}

// testYouTubeDeps returns the account dialog's dependencies over adder, with their calls run at
// once and the countdown counted by now.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//   - now: the clock.
//
// Returns:
//   - accountdialog.Deps: the dependencies.
func testYouTubeDeps(t *testing.T, adder *accountstest.YouTube, now func() time.Time) accountdialog.Deps {
	t.Helper()

	accts := accountstest.NewAccounts(t)
	accts.YouTube = adder

	return accountdialog.Deps{
		Parent: t.Context(), Accounts: accts, Logins: nil,
		Tools: &youtube.Tools{Probe: adder.Probe, Browsers: adder.Browsers}, Run: testRun(t), Now: now,
	}
}
