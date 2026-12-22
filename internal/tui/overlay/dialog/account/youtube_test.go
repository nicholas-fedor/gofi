// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// The labels of the YouTube form's controls, as its boards show them, which a test finds a control
// by.
const (
	// cookiesLabel is the Browser cookies row.
	cookiesLabel = "Browser cookies"
	// googleLabel is the Google account row.
	googleLabel = "Google account"
	// profileLabel is the profile picker's label.
	profileLabel = "Profile"
	// addLabel is Add source.
	addLabel = "Add source"
)

// clientShown is as much of the boards' client ID as shows in the form's Client ID field.
var clientShown = accounts.BoardClientID[:24]

// boardYouTube returns the YouTube source the Sources board lists, to sign in to again.
//
// Returns:
//   - *ask.Source: the source.
func boardYouTube() *ask.Source {
	return &ask.Source{Key: accounts.YouTubeKey, Name: "YouTube", URL: "", User: ""}
}

// ytDeps returns the dialogs' dependencies over a manager that sends its YouTube calls to the
// adder, with the adder's yt-dlp and browsers. The login is how the edited source signs in to its
// account.
//
// The boards' clock counts the countdown.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//   - login: how the edited source signs in.
//
// Returns:
//   - Deps: the dependencies.
func ytDeps(t *testing.T, adder *accounts.YouTube, login youtubelogin.Login) Deps {
	t.Helper()

	accts := accounts.NewAccounts(t)
	accts.YouTube = adder

	dep := deps(t, accts)
	dep.Tools = &youtube.Tools{Probe: adder.Probe, Browsers: adder.Browsers}
	dep.Logins = func(string) (youtubelogin.Login, bool) { return login, login.Google }
	dep.Now = designtest.Now

	return dep
}

// withProfiles returns dep with yt-dlp found as the boards find it and browser found alone on the
// computer with profiles, without recording a call for the find.
//
// Parameters:
//   - dep: the dependencies.
//   - browser: the browser's name.
//   - profiles: the browser's profiles.
//
// Returns:
//   - Deps: the changed dependencies.
func withProfiles(dep Deps, browser string, profiles ...string) Deps {
	dep.Tools = &youtube.Tools{
		Probe: func(context.Context) toolchain.Toolchain { return accounts.BoardToolchain() },
		Browsers: func(context.Context) ([]browsers.Found, error) {
			return []browsers.Found{{Browser: browser, Profiles: profiles, Found: true}}, nil
		},
	}

	return dep
}

// newFakeYouTube returns an adder that finds the boards' yt-dlp with Deno.
//
// It starts its sign-ins against a fresh fake Google and adds the boards' YouTube source.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accounts.YouTube: the adder.
func newFakeYouTube(t *testing.T) *accounts.YouTube {
	t.Helper()

	return accounts.NewAccounts(t).YouTube
}

// ytAdd returns the dialog that adds a YouTube source over adder.
//
// Clicks check the rows mode names. The focus is in the Client ID field once the Google account row
// is checked.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//   - mode: the rows to check.
//
// Returns:
//   - *Dialog: the dialog.
func ytAdd(t *testing.T, adder *accounts.YouTube, mode accounts.Ways) *Dialog {
	t.Helper()

	return ytChecked(t, New(ytDeps(t, adder, youtubelogin.Login{}), named(t, gofiaccounts.KindYouTube)), mode)
}

// ytChecked checks the rows of the dialog's form that the mode turns on and returns the dialog.
//
// A click on the Client ID field checks the Google account row and leaves the focus in the field.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - mode: the rows to check.
//
// Returns:
//   - *Dialog: the same dialog.
func ytChecked(t *testing.T, d *Dialog, mode accounts.Ways) *Dialog {
	t.Helper()
	t.Cleanup(d.Release)

	if mode.Cookies {
		ytClick(t, d, cookiesLabel)
	}

	if mode.Google {
		ytClick(t, d, signindialog.ClientIDCopy)
	}

	return d
}

// ytEdit returns the Edit dialog of the boards' YouTube source over the YouTube of the dependencies
// passed in.
//
// The outcomes of what the dialog starts as it opens have been delivered to it.
//
// Parameters:
//   - t: the test.
//   - dep: the dependencies.
//
// Returns:
//   - *Dialog: the dialog.
func ytEdit(t *testing.T, dep Deps) *Dialog {
	t.Helper()

	d := newEdit(dep, named(t, gofiaccounts.KindYouTube), boardYouTube())
	t.Cleanup(d.Release)

	landOpen(t, d)

	return d
}

// boardCookiesLogin returns the sign-in of the Edit YouTube board's source, Brave's cookies alone.
//
// Returns:
//   - youtubelogin.Login: the sign-in.
func boardCookiesLogin() youtubelogin.Login {
	return youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "", Google: false}
}

// landOpen runs what a dialog starts as it opens and hands it the outcomes, which it must take.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
func landOpen(t *testing.T, d *Dialog) {
	t.Helper()

	for _, msg := range openOutcomes(t, d) {
		_, _, ok := d.Land(msg)
		require.True(t, ok)
	}
}

// openOutcomes runs what a dialog starts as it opens and returns the outcomes, in the order it
// asked for them.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - []tea.Msg: the outcomes.
func openOutcomes(t *testing.T, d *Dialog) []tea.Msg {
	t.Helper()

	cmd := d.open()
	require.NotNil(t, cmd)

	msgs := []tea.Msg{cmd()}
	if batch, ok := msgs[0].(tea.BatchMsg); ok {
		msgs = msgs[:0]

		for _, each := range batch {
			if each != nil {
				msgs = append(msgs, each())
			}
		}
	}

	return msgs
}

// ytControl returns the place in the focus order of a control of the dialog's form. The control is
// the one at the first cell where the frame reads the text passed in, which is the start of the
// control's label, title, or text.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - text: the text on the control.
//
// Returns:
//   - int: the place in the focus order.
func ytControl(t *testing.T, d *Dialog, text string) int {
	t.Helper()

	cv := drawn(t, d)

	for row, line := range strings.Split(cv.Plain(), "\n") {
		before, _, ok0 := strings.Cut(line, text)
		if !ok0 {
			continue
		}

		col := len([]rune(before))

		var found any

		for _, zone := range cv.Zones() {
			if col >= zone.Cells.Col && col < zone.Cells.Col+zone.Cells.Width && row >= zone.Cells.Row && row < zone.Cells.Row+zone.Cells.Height {
				found = zone.Tag
			}
		}

		tag, ok := found.(dialog.ControlZone)
		require.True(t, ok, "no control at %q", text)

		return tag.Index
	}

	require.Failf(t, "no such text", "%q", text)

	return -1
}

// ytClick clicks the control of the dialog's form that shows the text passed in, and fails the test
// when the click closes the dialog.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - text: the text on the control.
func ytClick(t *testing.T, d *Dialog, text string) {
	t.Helper()

	_, closed := d.Click(ytControl(t, d, text))
	require.False(t, closed, "after a click on %q", text)
}

// ytType clicks the field of the dialog's form under the label passed in, empties it, and pastes
// the text into it.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - label: the field's label.
//   - text: the text to paste.
func ytType(t *testing.T, d *Dialog, label, text string) {
	t.Helper()

	ytClick(t, d, label)
	designtest.Keys(t, d, keymap.ClearLine)
	d.Paste(text)
}

// ytClient types the boards' OAuth client into the dialog's form, which checks the Google account
// row.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
func ytClient(t *testing.T, d *Dialog) {
	t.Helper()

	ytType(t, d, signindialog.ClientIDCopy, accounts.BoardClientID)
	ytType(t, d, signindialog.ClientSecretCopy, accounts.BoardClientSecret)
}

// ytMode returns the rows the dialog's form shows checked.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - accounts.Ways: the rows.
func ytMode(t *testing.T, d *Dialog) accounts.Ways {
	t.Helper()

	login := youtubelogin.Login{Cookies: nil, Channel: "", Google: false}

	for line := range strings.SplitSeq(drawn(t, d).Plain(), "\n") {
		checked := strings.Contains(line, style.GlyphChecked+" ")

		switch {
		case strings.Contains(line, cookiesLabel) && checked:
			login.Cookies = &browsers.Cookies{Browser: browsers.FallbackBrowser, Profile: ""}
		case strings.Contains(line, googleLabel) && checked:
			login.Google = true
		default:
			// The line shows no checked row.
		}
	}

	return accounts.WaysOf(login)
}

// ytSubmit asks the dialog's form for its add or save.
//
// Parameters:
//   - d: the dialog.
//
// Returns:
//   - tea.Cmd: the add or save.
func ytSubmit(d *Dialog) tea.Cmd {
	cmd, _ := d.ownPress(youtube.Press{Submit: true, Closed: false})

	return cmd
}

// youtubeCodeBoard returns the Add YouTube dialog its Google code board shows, with the code
// waiting for approval, 29:41 left by the boards' clock, and the focus on Copy link.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Dialog: the dialog.
func youtubeCodeBoard(t *testing.T) *Dialog {
	t.Helper()

	adder := newFakeYouTube(t)
	adder.Hold = true

	clock := designtest.Now()
	dep := ytDeps(t, adder, youtubelogin.Login{})
	dep.Now = func() time.Time { return clock }

	d := ytChecked(t, New(dep, named(t, gofiaccounts.KindYouTube)), accounts.Ways{Google: true})
	ytClient(t, d)

	_, _ = land(t, d, ytSubmit(d))
	require.True(t, d.alone())

	// The clock moves on to leave 29:41 and half a second, since the countdown shows whole seconds
	// and the dialog receives the code's life a few milliseconds short of 30 minutes.
	clock = clock.Add(accounts.GoogleCodeLife - accounts.BoardGoogleLeft - time.Second/2)
	require.Contains(t, drawn(t, d).Plain(), "expires in 29:41")

	return d
}

// TestNewYouTubeDialogs covers the YouTube dialogs as they open. An add is titled Add YouTube, and
// an edit is titled Edit and the source's name.
//
// Each shows the form, with no code alone.
func TestNewYouTubeDialogs(t *testing.T) {
	t.Parallel()

	add := ytAdd(t, newFakeYouTube(t), accounts.Ways{})
	assert.Equal(t, "Add YouTube", add.title)
	assert.False(t, add.alone())
	assert.True(t, add.ownShows())
	assert.Equal(t, ytControl(t, add, cookiesLabel), designtest.Focused(t, add), "the focus is on the form's first row")

	edit := ytEdit(t, ytDeps(t, newFakeYouTube(t), boardCookiesLogin()))
	assert.Equal(t, "Edit YouTube", edit.title)
	assert.False(t, edit.alone())
	assert.True(t, edit.ownShows())
	assert.Equal(t, ytControl(t, edit, form.NameCopy), designtest.Focused(t, edit), "the focus is on the name")
}

// TestYouTubeSignIn covers signing in to a YouTube source again, in a dialog titled after the
// source and as tall as Link Plex. The line naming Google's device page shows while Google is asked
// for a code. Then Google's code shows as Google gives it.
func TestYouTubeSignIn(t *testing.T) {
	t.Parallel()

	accts := accounts.NewAccounts(t)
	accts.YouTube.Hold = true

	d := newSignIn(deps(t, accts), named(t, gofiaccounts.KindYouTube), boardYouTube())
	t.Cleanup(d.Release)

	cmd := d.open()
	require.NotNil(t, cmd, "the code is asked for as the dialog opens")

	frame := drawn(t, d).Plain()
	assert.Contains(t, frame, "╭─ Sign in to YouTube")
	assert.Contains(t, frame, "Go to www.google.com/device and enter:")
	assert.Contains(t, frame, "◐ "+status.ConnectingCopy)
	assert.NotContains(t, frame, "╭───────────────────╮", "no code before Google gives one")

	land(t, d, cmd)

	assert.Contains(t, drawn(t, d).Plain(), "│     "+googletest.UserCode+"     │")
	assert.Equal(t, "again "+accounts.YouTubeKey, accts.YouTube.Called())
	assert.Equal(t, New(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindPlex)).Gaps(), d.Gaps(),
		"the code leaves out the rows Link Plex leaves out")
}

// TestYouTubeRelease covers the dialog closing while Google's code waits.
//
// The wait for approval stops, and the form wipes the client ID and secret. Neither shows in the
// form the dialog falls back to, nor in the dialog that what the form holds opens again.
func TestYouTubeRelease(t *testing.T) {
	t.Parallel()

	d := youtubeCodeBoard(t)
	d.Release()

	assert.False(t, d.pending.Waiting(), "the wait stopped")
	require.True(t, d.ownShows(), "the form shows once the code is gone")

	frame := drawn(t, d).Plain()
	assert.NotContains(t, frame, clientShown, "the client ID is wiped")
	assert.NotContains(t, frame, style.GlyphMask, "the client secret is wiped")

	again := reopened(ytDeps(t, newFakeYouTube(t), youtubelogin.Login{}), &secretsMsg{
		Err: nil, held: d.own.Held(), src: nil, Key: "", kind: named(t, gofiaccounts.KindYouTube), mode: modeAdd,
	}, nil)
	t.Cleanup(again.Release)

	frame = drawn(t, again).Plain()
	assert.NotContains(t, frame, clientShown, "what the form holds keeps no client ID")
	assert.NotContains(t, frame, style.GlyphMask, "nor any client secret")
}

// TestYouTubeReopen covers the dialogs a handover to the secrets store opens again:
//   - an add, with its form back.
//   - an edit that was signing in to Google, with its Google account row checked and the focus in
//     the Client ID field.
//   - an edit that was not.
//   - a sign-in again.
func TestYouTubeReopen(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	dep := ytDeps(t, adder, boardCookiesLogin())

	signing := ytAdd(t, newFakeYouTube(t), accounts.Ways{Cookies: true, Google: true})
	landOpen(t, signing)
	ytClient(t, signing)

	held := signing.own.Held()

	add := reopened(dep, &secretsMsg{Err: nil, held: held, src: nil, Key: "", kind: named(t, gofiaccounts.KindYouTube), mode: modeAdd}, nil)
	t.Cleanup(add.Release)

	assert.Equal(t, accounts.Ways{Cookies: true, Google: true}, ytMode(t, add))
	assert.Contains(t, drawn(t, add).Plain(), clientShown)

	edit := reopened(dep, &secretsMsg{Err: nil, held: held, src: nil, Key: accounts.YouTubeKey, kind: named(t, gofiaccounts.KindYouTube), mode: modeEdit},
		boardYouTube())
	t.Cleanup(edit.Release)

	assert.Equal(t, accounts.Ways{Cookies: true, Google: true}, ytMode(t, edit))
	assert.Equal(t, ytControl(t, edit, signindialog.ClientIDCopy), designtest.Focused(t, edit))
	assert.NotContains(t, drawn(t, edit).Plain(), clientShown, "an edit starts again from the source")

	cookies := ytAdd(t, newFakeYouTube(t), accounts.Ways{Cookies: true})

	plain := reopened(dep, &secretsMsg{
		Err: nil, held: cookies.own.Held(), src: nil, Key: accounts.YouTubeKey, kind: named(t, gofiaccounts.KindYouTube), mode: modeEdit,
	}, boardYouTube())
	t.Cleanup(plain.Release)

	assert.Equal(t, accounts.Ways{Cookies: true}, ytMode(t, plain))
	assert.Equal(t, ytControl(t, plain, form.NameCopy), designtest.Focused(t, plain))

	again := reopened(dep, &secretsMsg{Err: nil, held: nil, src: nil, Key: accounts.YouTubeKey, kind: named(t, gofiaccounts.KindYouTube), mode: modeSignIn},
		boardYouTube())
	t.Cleanup(again.Release)
	assert.Nil(t, again.own, "signing in again shows no form")
	assert.Equal(t, "Sign in to YouTube", again.title)
}
