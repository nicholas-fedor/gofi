// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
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

// useYouTube has adder answer a model's YouTube calls: its sign-ins and edits through accts,
// which the model signs in through, and the check of yt-dlp and the browsers.
//
// Parameters:
//   - opts: the model's options.
//   - accts: the accounts the model signs in through.
//   - adder: the adder.
func useYouTube(opts *modelOptions, accts *accountstest.Accounts, adder *accountstest.YouTube) {
	accts.YouTube = adder
	opts.SignIn, opts.YouTube = accts, YouTubeTools{Probe: adder.Probe, Browsers: adder.Browsers}
}

// youtubeRig returns a flow rig whose model adds YouTube sources through a fake adder.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *flowRig: the rig.
//   - *accountstest.YouTube: the adder.
func youtubeRig(t *testing.T) (*flowRig, *accountstest.YouTube) {
	t.Helper()

	rig := newFlowRig(t, false)
	adder := newFakeYouTube(t)
	useYouTube(&rig.model.opts, rig.accts, adder)

	return rig, adder
}

// landCookiesLogin has the Sources view of a rig read the details of the YouTube source of the
// Edit YouTube board, which reads Brave's cookies and keeps no Google account.
func landCookiesLogin(t *testing.T, rig *flowRig) {
	t.Helper()

	rig.admin.Listed = []accounts.Account{accountstest.YouTubeCookiesAccount()}
	rig.send(t, rig.model.view.sources.Open()())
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

	d := accountdialog.New(testYouTubeDeps(t, newFakeYouTube(t), library.BoardNow), accountdialog.YouTube())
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
	d := accountdialog.New(testYouTubeDeps(t, adder, func() time.Time { return at }), accountdialog.YouTube())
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

// youTubeMode returns the ways to reach the account a YouTube dialog's form shows checked, as
// its rows' check boxes draw them.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - youtubelogin.Mode: the ways, [youtubelogin.ModeNone] for neither.
func youTubeMode(t *testing.T, d *accountdialog.Dialog) youtubelogin.Mode {
	t.Helper()

	var login youtubelogin.Login

	for line := range strings.SplitSeq(drawnDialog(t, d), "\n") {
		checked := strings.Contains(line, style.GlyphChecked)

		switch {
		case strings.Contains(line, "Browser cookies") && checked:
			login.Cookies = &browsers.Cookies{Browser: "firefox", Profile: ""}
		case strings.Contains(line, "Google account") && checked:
			login.Google = true
		default:
			// Another line of the form.
		}
	}

	return login.Mode()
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
		Tools: accountdialog.Tools{Probe: adder.Probe, Browsers: adder.Browsers}, Run: testRun(t), Now: now,
	}
}
