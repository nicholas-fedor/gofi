// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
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
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// approveGoogle delivers the start of a Google sign-in, whose code must show alone, and then its
// approval, and reports whether the dialog closed.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - start: starts the sign-in.
//
// Returns:
//   - bool: whether the dialog closed.
func approveGoogle(t *testing.T, d *Dialog, start tea.Cmd) bool {
	t.Helper()

	wait, closed := land(t, d, start)
	require.False(t, closed)
	require.True(t, d.alone())

	batch, ok := wait().(tea.BatchMsg)
	require.True(t, ok, "the wait and the countdown's tick")

	_, closed = land(t, d, batch[0])

	return closed
}

// pickProfile opens the profile picker of the dialog's form and chooses another entry by key. The
// entry is the number of steps passed in below the one chosen, or above it for a negative number.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - steps: how many entries down to go.
func pickProfile(t *testing.T, d *Dialog, steps int) {
	t.Helper()

	ytClick(t, d, profileLabel)

	key := keymap.Down
	if steps < 0 {
		key, steps = keymap.Up, -steps
	}

	for range steps {
		designtest.Keys(t, d, key)
	}

	designtest.Keys(t, d, keymap.Enter)
}

// TestYouTubeAddWithoutAccount covers Add source with neither row checked.
//
// The add runs with no account, once for two presses, reads Adding… while it runs, and closes the
// dialog.
func TestYouTubeAddWithoutAccount(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := ytAdd(t, adder, accounts.Ways{})
	ytClick(t, d, googleLabel)
	ytClick(t, d, googleLabel)
	designtest.Keys(t, d, keymap.NextFocus, keymap.NextFocus)
	require.Equal(t, ytControl(t, d, addLabel), designtest.Focused(t, d))

	add, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, add)
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.status)
	assert.Nil(t, ytSubmit(d), "one add at a time")

	_, closed = land(t, d, add)
	assert.True(t, closed)
	assert.Equal(t, "anonymous", adder.Called())
}

// TestYouTubeAddCookies covers Add source with the browser cookies alone.
//
// A profile yt-dlp cannot read is refused in the status line. A readable one adds the cookies, and
// a failure goes back to the form with the focus on Add source.
func TestYouTubeAddCookies(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := ytChecked(t, New(withProfiles(ytDeps(t, adder, youtubelogin.Login{}), "firefox", "-work", "work"), named(t, gofiaccounts.KindYouTube)),
		accounts.Ways{})
	landOpen(t, d)
	ytClick(t, d, cookiesLabel)

	pickProfile(t, d, 1)
	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "The profile cannot start with - or hold ::", Tone: form.ToneFailed}, d.status)

	pickProfile(t, d, 1)

	adder.Err = toolchain.ErrNoYtdlp

	_, closed := land(t, d, ytSubmit(d))
	assert.False(t, closed)
	assert.True(t, d.ownShows())
	assert.Equal(t, ytControl(t, d, addLabel), designtest.Focused(t, d))
	assert.Equal(t, form.Status{Text: "yt-dlp not found · Browser cookies need it", Tone: form.ToneFailed}, d.status)
	assert.Equal(t, "cookies firefox:work", adder.Called())
}

// TestYouTubeAddGoogle covers Add source with the Google account.
//
// An empty client ID or secret is refused in the status line. Then Google gives a code, which shows
// alone with the focus on Copy link and its countdown, and its approval adds the source.
func TestYouTubeAddGoogle(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := ytAdd(t, adder, accounts.Ways{Google: true})

	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, d.status)

	ytType(t, d, signindialog.ClientIDCopy, accounts.BoardClientID)
	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "Enter the client secret", Tone: form.ToneFailed}, d.status)

	ytType(t, d, signindialog.ClientSecretCopy, accounts.BoardClientSecret)

	start := ytSubmit(d)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)
	assert.True(t, d.ownShows(), "the form shows while Google is asked for a code")

	wait, closed := land(t, d, start)
	require.False(t, closed)
	require.NotNil(t, wait)
	assert.True(t, d.alone())
	assert.Equal(t, googletest.UserCode, d.pending.Code())
	assert.Equal(t, d.control(copyControl), designtest.Focused(t, d))
	assert.Equal(t, []string{copyControl, copyCodeControl, cancelControl}, d.buttons())
	_, countdown, found := strings.Cut(designtest.StatusLine(t, d).Text, signindialog.ExpiresCopy)
	require.True(t, found, "the status line counts the code down")

	minutes, seconds, _ := strings.Cut(countdown, ":")
	left, err := time.ParseDuration(minutes + "m" + seconds + "s")
	require.NoError(t, err)
	assert.InDelta(t, float64(30*time.Minute), float64(left), float64(time.Minute))

	batch, ok := wait().(tea.BatchMsg)
	require.True(t, ok, "the wait and the countdown's tick")

	_, closed = land(t, d, batch[0])
	assert.True(t, closed)
	assert.Equal(t, "start "+accounts.BoardClientID+" "+accounts.BoardClientSecret+"\ngoogle", adder.Called())
}

// TestYouTubeAddBoth covers Add source with both rows checked. A profile yt-dlp cannot read is
// refused before Google is asked for a code. With a readable one, the approval adds the source
// with its cookies beside the Google account.
func TestYouTubeAddBoth(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	dep := withProfiles(ytDeps(t, adder, youtubelogin.Login{}), "brave", "-work")
	dep.Tools.Probe = adder.Probe

	d := ytChecked(t, New(dep, named(t, gofiaccounts.KindYouTube)), accounts.Ways{})
	landOpen(t, d)
	ytClick(t, d, cookiesLabel)
	ytClient(t, d)

	pickProfile(t, d, 1)
	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "The profile cannot start with - or hold ::", Tone: form.ToneFailed}, d.status)
	assert.Equal(t, "probe", adder.Called(), "Google is not asked for a code")

	pickProfile(t, d, -1)

	assert.True(t, approveGoogle(t, d, ytSubmit(d)))
	assert.Equal(t, "probe\nstart "+accounts.BoardClientID+" "+accounts.BoardClientSecret+"\ngoogle brave",
		adder.Called())
}

// TestYouTubeEditSave covers Save of an edit without Google.
//
// An empty name and a profile yt-dlp cannot read are refused. A save renames the source with the
// cookies checked, reading Saving… while it runs. An unchecked row saves the source with no
// account.
func TestYouTubeEditSave(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	dep := withProfiles(ytDeps(t, adder, boardCookiesLogin()), "brave", "-work")
	dep.Tools.Probe = adder.Probe

	d := ytEdit(t, dep)

	ytType(t, d, form.NameCopy, " ")
	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	ytType(t, d, form.NameCopy, "Tubes")
	pickProfile(t, d, 1)
	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "The profile cannot start with - or hold ::", Tone: form.ToneFailed}, d.status)

	pickProfile(t, d, -1)

	save := ytSubmit(d)
	assert.Equal(t, form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}, d.status)

	_, closed := land(t, d, save)
	assert.True(t, closed)

	ytClick(t, d, cookiesLabel)
	_, closed = land(t, d, ytSubmit(d))
	assert.True(t, closed)

	assert.Equal(t, "probe\nedit "+accounts.YouTubeKey+" Tubes cookies from Brave\n"+
		"edit "+accounts.YouTubeKey+" Tubes no account", adder.Called())
}

// TestYouTubeEditGoogleOn covers an edit that turns on the Google account of a source that has
// none.
//
// An empty client ID is refused. Then the save waits for Google's code, whose approval saves the
// edit with the Google account, beside the cookies when that row is still checked.
func TestYouTubeEditGoogleOn(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name    string
		want    string
		cookies bool
	}{
		{name: "beside the cookies", cookies: true, want: " brave"},
		{name: "alone", cookies: false, want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			adder := newFakeYouTube(t)
			d := ytEdit(t, ytDeps(t, adder, boardCookiesLogin()))

			if !tt.cookies {
				ytClick(t, d, cookiesLabel)
			}

			ytClick(t, d, googleLabel)
			assert.Nil(t, ytSubmit(d))
			assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, d.status)

			ytClient(t, d)

			assert.True(t, approveGoogle(t, d, ytSubmit(d)))
			assert.Equal(t, "probe\nstart "+accounts.BoardClientID+" "+accounts.BoardClientSecret+"\n"+
				"edit google "+accounts.YouTubeKey+" YouTube"+tt.want, adder.Called())
		})
	}
}

// TestYouTubeEditGoogleKept covers the edit of a source that keeps a Google sign-in.
//
// A save with the row checked uses it again with the cookies chosen, and one with the row unchecked
// keeps it unused. A new client asks Google for a code first, and an empty client ID is refused.
func TestYouTubeEditGoogleKept(t *testing.T) {
	t.Parallel()

	both := youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true}
	adder := newFakeYouTube(t)

	kept := ytEdit(t, ytDeps(t, adder, both))
	assert.Equal(t, accounts.Ways{Cookies: true, Google: true}, ytMode(t, kept), "a source with both shows both rows checked")
	assert.Contains(t, drawn(t, kept).Plain(), "Brave", "the browser stays once the browsers are found")

	ytClick(t, kept, "Brave")
	designtest.Keys(t, kept, keymap.Down, keymap.Enter)

	_, closed := land(t, kept, ytSubmit(kept))
	assert.True(t, closed)

	left := ytEdit(t, ytDeps(t, adder, both))
	ytClick(t, left, googleLabel)

	_, closed = land(t, left, ytSubmit(left))
	assert.True(t, closed)

	key := accounts.YouTubeKey
	assert.Equal(t, "probe\nclient "+key+"\nedit "+key+" YouTube cookies from Zen · Google account\n"+
		"probe\nclient "+key+"\nedit "+key+" YouTube cookies from Brave", adder.Called())

	again := newFakeYouTube(t)
	client := ytEdit(t, ytDeps(t, again, both))
	assert.Contains(t, drawn(t, client).Plain(), clientShown, "the kept client ID shows")

	ytType(t, client, signindialog.ClientIDCopy, "")
	ytType(t, client, signindialog.ClientSecretCopy, accounts.BoardClientSecret)
	assert.Nil(t, ytSubmit(client))
	assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, client.status)

	ytType(t, client, signindialog.ClientIDCopy, accounts.BoardClientID)

	assert.True(t, approveGoogle(t, client, ytSubmit(client)))
	assert.Equal(t, "probe\nclient "+key+"\nstart "+accounts.BoardClientID+" "+accounts.BoardClientSecret+"\n"+
		"edit google "+key+" YouTube brave", again.Called())
}

// TestYouTubeFitsCompact covers the code step fitted to the 10 rows of a short area.
//
// The dialog leaves out its blank rows first, and the page, the code, the status line, and Copy
// link still show inside its borders.
func TestYouTubeFitsCompact(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	code := canvas.New(signindialog.CodeWidth, 10, pal.Base)
	box.DrawFitted(code, &layout.Rect{Col: 0, Row: 0, Width: signindialog.CodeWidth, Height: 10}, youtubeCodeBoard(t), pal)

	for _, text := range []string{"Go to", "GQVQ-JKEC", "Waiting for approval", signindialog.CopyLinkCopy, "╰──"} {
		assert.Contains(t, code.Plain(), text)
	}
}

// TestYouTubeMenuOverShortArea covers the menu of a dialog fitted to a short area.
//
// It hangs from the picker as the fitted box shows it and keeps to the area. The menu of a dialog
// whose picker row the area leaves out does not show.
func TestYouTubeMenuOverShortArea(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := browserMenuBoard(t)
	area := dialog.Area(120, 26)

	cv := canvas.New(120, 26, pal.Base)
	box.DrawFitted(cv, &area, d, pal)

	lines := strings.Split(cv.Plain(), "\n")
	rect, ok := box.Drawn(cv)
	require.True(t, ok)

	entry := -1

	for row, line := range lines {
		if strings.Contains(line, "│ Whale     │") {
			entry = row
		}
	}

	require.GreaterOrEqual(t, entry, 0, "the menu shows")
	assert.Less(t, entry, area.Row+area.Height)
	assert.GreaterOrEqual(t, rect.Height, 0)

	gone := canvas.New(120, 36, pal.Base)
	tall := dialog.Area(120, 36)
	d.DrawOver(gone, &tall, &layout.Rect{Col: 28, Row: 0, Width: box.FormWidth, Height: 3}, pal)
	assert.NotContains(t, gone.Plain(), "Whale")
}

// browserMenuBoard returns the Add YouTube dialog of the browser menu board.
//
// It gets there through the keys a user would give it. The Browser cookies row is checked with the
// browsers found, and the browser picker's menu is open.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Dialog: the dialog.
func browserMenuBoard(t *testing.T) *Dialog {
	t.Helper()

	d := New(ytDeps(t, newFakeYouTube(t), youtubelogin.Login{}), named(t, gofiaccounts.KindYouTube))
	landOpen(t, d)

	designtest.Keys(t, d, keymap.Space, keymap.NextFocus, keymap.Enter)

	t.Cleanup(d.Release)

	return d
}

// TestYouTubeScrollPicker covers the wheel over the dialog while the profile picker's menu is open,
// where each step moves the menu's cursor. Enter then adds the profile the wheel stopped on.
func TestYouTubeScrollPicker(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := ytChecked(t, New(withProfiles(ytDeps(t, adder, youtubelogin.Login{}), "firefox", "-work", "work"), named(t, gofiaccounts.KindYouTube)),
		accounts.Ways{})
	landOpen(t, d)
	ytClick(t, d, cookiesLabel)
	ytClick(t, d, profileLabel)

	assert.Nil(t, d.Scroll(keymap.Down))
	d.Scroll(keymap.Down)
	designtest.Keys(t, d, keymap.Enter)

	land(t, d, ytSubmit(d))
	assert.Equal(t, "cookies firefox:work", adder.Called())
}

// TestYouTubeHoverPicker covers the pointer over the dialog while the browser picker's menu is
// open.
//
// The dialog says its menu shows, and the entry under the pointer takes the menu's cursor, so enter
// chooses that browser. A zone that is no entry leaves the cursor. A dialog without the YouTube
// form shows no menu and takes no hover.
func TestYouTubeHoverPicker(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := browserMenuBoard(t)
	require.True(t, d.MenuOpen())

	area := dialog.Area(120, 36)
	cv := canvas.New(120, 36, pal.Base)
	box.DrawFitted(cv, &area, d, pal)

	entry := -1

	for row, line := range strings.Split(cv.Plain(), "\n") {
		before, _, found := strings.Cut(line, "│ Zen ")
		if !found {
			continue
		}

		zone, _ := cv.Zones().At(len([]rune(before))+2, row)
		tag, isControl := zone.Tag.(dialog.ControlZone)
		require.True(t, isControl, "the entry is a control of the dialog")

		entry = tag.Index
	}

	require.GreaterOrEqual(t, entry, 0, "the menu lists Zen")

	d.Hover(entry)
	d.Hover(0)
	designtest.Keys(t, d, keymap.Enter)
	assert.False(t, d.MenuOpen(), "enter closed the menu")

	plain := drawn(t, d).Plain()
	assert.Contains(t, plain, "Zen", "enter chose the entry under the pointer")
	assert.NotContains(t, plain, "Brave")

	fields := New(ytDeps(t, newFakeYouTube(t), youtubelogin.Login{}), named(t, gofiaccounts.KindSubsonic))
	t.Cleanup(fields.Release)

	fields.Hover(0)
	assert.False(t, fields.MenuOpen())
}
