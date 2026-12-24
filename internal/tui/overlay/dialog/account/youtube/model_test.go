// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// word words a failure as a dialog's kind would, in a line no other part of the form writes. The
// line shows a test that the form passed the failure to its dialog.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func word(err error) form.Status {
	return form.Status{Text: "worded: " + err.Error(), Tone: form.ToneFailed}
}

// ytDeps returns the form's dependencies, whose YouTube calls go to the adder, with the adder's
// yt-dlp and browsers. The login is how the edited source signs in.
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

	return Deps{
		Accounts: adder, Logins: func(string) (youtubelogin.Login, bool) { return login, login.Google },
		Run: designtest.Run(t), Tools: Tools{Probe: adder.Probe, Browsers: adder.Browsers},
	}
}

// newFakeYouTube returns an adder that finds the boards' yt-dlp with Deno. It starts its sign-ins
// against a fresh fake Google and adds the boards' YouTube source.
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

// boardYouTube returns the boards' YouTube source, by key and name.
//
// Returns:
//   - *ask.Source: the source.
func boardYouTube() *ask.Source {
	return &ask.Source{Key: accounts.YouTubeKey, Name: "YouTube", URL: "", User: "", Method: ""}
}

// ytAdd returns the form an add opens over adder, with a status line of its own, the rows mode
// names checked, and the focus in the Client ID field once the Google account row is.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//   - mode: the rows to check.
//
// Returns:
//   - *Form: the form.
func ytAdd(t *testing.T, adder *accounts.YouTube, mode accounts.Ways) *Form {
	t.Helper()

	f := New(&Host{
		Status: new(form.Status), Src: nil, Word: word, Deps: ytDeps(t, adder, youtubelogin.Login{}),
	})
	t.Cleanup(f.Release)

	f.cookies = mode.Cookies
	f.google = mode.Google

	if f.google {
		f.focus = clientIDControl
	}

	return f
}

// ytEdit returns the form the edit of the boards' YouTube source opens over adder.
//
// The source signs in as the login says, and keeps a Google sign-in when the login has one. The
// outcomes of what the form starts as it opens have been delivered to it.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//   - login: how the source signs in.
//
// Returns:
//   - *Form: the form.
func ytEdit(t *testing.T, adder *accounts.YouTube, login youtubelogin.Login) *Form {
	t.Helper()

	f := New(&Host{Status: new(form.Status), Src: boardYouTube(), Word: word, Deps: ytDeps(t, adder, login)})
	t.Cleanup(f.Release)

	landOpen(t, f)

	return f
}

// boardCookiesLogin returns the sign-in of the Edit YouTube board's source, Brave's cookies alone.
//
// Returns:
//   - youtubelogin.Login: the sign-in.
func boardCookiesLogin() youtubelogin.Login {
	return youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "", Google: false}
}

// landOpen runs what a form starts as it opens and hands it the outcomes, which it must take.
//
// Parameters:
//   - t: the test.
//   - f: the form.
func landOpen(t *testing.T, f *Form) {
	t.Helper()

	cmd := f.Open()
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

	for _, msg := range msgs {
		require.True(t, f.Land(msg))
	}
}

// youtubeFormBoard returns the Add YouTube form its board shows. yt-dlp is checked, and the
// Google account row is checked with the client ID and secret typed in. The Browser cookies row is
// unchecked, and the focus is on the secret.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Form: the form.
func youtubeFormBoard(t *testing.T) *Form {
	t.Helper()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{Google: true})
	landOpen(t, f)

	f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewMaskedInput()
	f.clientSecret.Insert(accounts.BoardClientSecret)
	f.focus = secretControl

	return f
}

// browserMenuBoard returns the Add YouTube form of the browser menu board, with the Browser cookies
// row checked, the browsers found, and the browser picker's menu open.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Form: the form.
func browserMenuBoard(t *testing.T) *Form {
	t.Helper()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{Cookies: true})
	landOpen(t, f)

	f.focus = browserControl
	youtubeKeys(t, f, keymap.Enter)
	require.True(t, f.menu.open)

	return f
}

// TestNewYouTubeForm covers the form as an add opens it:
//   - both rows are unchecked, with the focus on the Browser cookies row.
//   - Firefox is in the picker.
//   - the check of yt-dlp runs.
//   - the client secret is masked.
func TestNewYouTubeForm(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{})
	assert.Equal(t, accounts.Ways{}, checkedMode(f))
	assert.Equal(t, cookiesControl, f.focus)
	assert.Equal(t, cookiesControl, f.focus)
	assert.Equal(t, "firefox", f.browserName(), "Firefox until the browsers on the computer are known")
	assert.Equal(t, form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy}, f.ytdlpStatus())
	assert.True(t, designtest.Masks(t, &f.clientSecret))
}

// TestNewYouTubeEdit covers the form as an edit opens it.
//
// The name is first in the focus order and in focus, and the source's rows are checked. Its browser
// and profile are picked even when the computer does not have them. It also covers the rows the
// name adds.
func TestNewYouTubeEdit(t *testing.T) {
	t.Parallel()

	login := youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "vivaldi", Profile: "Work"}, Google: false}
	f := ytEdit(t, newFakeYouTube(t), login)

	assert.Equal(t, nameControl, f.focus)
	assert.Equal(t, nameControl, f.controls()[0])
	assert.Same(t, &f.name, f.field())
	assert.Equal(t, accounts.Ways{Cookies: true}, checkedMode(f))
	assert.Equal(t, "vivaldi", f.browserName(), "the browser stays once the browsers are found")
	assert.Equal(t, "Work", f.profileName())
	assert.Equal(t, nameRows, f.top())

	youtubeKeys(t, f, keymap.Enter)
	assert.Equal(t, cookiesControl, f.focus, "enter moves on from the name")

	brave := ytEdit(t, newFakeYouTube(t), boardCookiesLogin())
	assert.Equal(t, "brave", brave.browserName())
	assert.Equal(t, lastUsedCopy, brave.profileTitle())

	unread := New(&Host{Status: new(form.Status), Src: boardYouTube(), Word: word, Deps: Deps{}})
	assert.Equal(t, accounts.Ways{}, checkedMode(unread), "an edit with no logins to read reaches no account")
}

// TestYouTubeControls covers the controls that take focus on the form and the field each focus
// edits. Those are each row, the fields of a checked row alone, then Cancel and Add source.
func TestYouTubeControls(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{})

	tests := []struct {
		want            []int
		cookies, google bool
	}{
		{want: []int{cookiesControl, googleControl, cancelControl, addControl}},
		{
			cookies: true,
			want:    []int{cookiesControl, browserControl, profileControl, googleControl, cancelControl, addControl},
		},
		{
			google: true,
			want:   []int{cookiesControl, googleControl, clientIDControl, secretControl, cancelControl, addControl},
		},
		{
			cookies: true, google: true,
			want: []int{
				cookiesControl, browserControl, profileControl, googleControl,
				clientIDControl, secretControl, cancelControl, addControl,
			},
		},
	}

	for _, tt := range tests {
		f.cookies, f.google = tt.cookies, tt.google
		assert.Equal(t, tt.want, f.controls(), "cookies %t, google %t", tt.cookies, tt.google)
	}

	for control, want := range map[int]*form.Input{
		clientIDControl: &f.clientID, secretControl: &f.clientSecret,
		browserControl: nil, profileControl: nil, addControl: nil,
	} {
		f.focus = control
		assert.Same(t, want, f.field(), "control %d", control)
	}
}

// TestYouTubeToggle covers checking and unchecking the rows. Each row and its fields belong to it,
// and the buttons belong to no row. A toggle clears a refusal in the status line, which a check of
// a checked row keeps.
func TestYouTubeToggle(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{Google: true})
	refused := form.Status{Text: status.MissingCopy + signindialog.ClientIDWhat, Tone: form.ToneFailed}

	*f.status = refused
	f.check(secretControl)
	assert.Equal(t, refused, *f.status, "the row was checked already")

	assert.True(t, f.toggle(profileControl))
	assert.Equal(t, accounts.Ways{Cookies: true, Google: true}, checkedMode(f))
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, *f.status)

	assert.True(t, f.toggle(googleControl))
	assert.True(t, f.toggle(browserControl))
	assert.Equal(t, accounts.Ways{}, checkedMode(f))

	assert.False(t, f.toggle(addControl))
	assert.False(t, f.checked(cancelControl))

	f.check(clientIDControl)
	assert.Equal(t, accounts.Ways{Google: true}, checkedMode(f))
}

// TestYouTubeRelease covers the form wiping the client ID and secret as the dialog closes, with the
// client ID it read from the store.
func TestYouTubeRelease(t *testing.T) {
	t.Parallel()

	f := youtubeFormBoard(t)
	f.keptID = secrets.New(accounts.BoardClientID)

	f.Release()

	assert.True(t, f.clientID.Empty())
	assert.True(t, f.clientSecret.Empty())
	assert.True(t, f.keptID.Empty())
}

// TestYouTubeHeld covers what the form keeps as it hands over to the secrets store.
//
// It keeps the cookies row, its browser and profile, and the client ID, but never the client
// secret. It also covers what an add opened again fills back in, with the focus and the status line
// on the client secret.
func TestYouTubeHeld(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{Cookies: true, Google: true})
	f.keepCookies(browsers.Cookies{Browser: "vivaldi", Profile: "Work"})
	f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewInput(accounts.BoardClientSecret)

	held := f.Held()
	assert.Equal(t, &youTubeHeld{
		clientID: secrets.New(accounts.BoardClientID), choice: browsers.Cookies{Browser: "vivaldi", Profile: "Work"},
		cookies: true, google: true,
	}, held)

	again := ytAdd(t, newFakeYouTube(t), accounts.Ways{})
	again.Restore(held)

	assert.Equal(t, accounts.Ways{Cookies: true, Google: true}, checkedMode(again))
	assert.True(t, again.picked, "the browsers found later keep the choice")
	assert.Equal(t, "vivaldi", again.browserName())
	assert.Equal(t, "Work", again.profileName())
	assert.Equal(t, accounts.BoardClientID, again.clientID.Text())
	assert.True(t, again.clientSecret.Empty())
	assert.Equal(t, secretControl, again.focus)
	assert.Equal(t, form.Status{Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed},
		*again.status)
}

// TestYouTubeRestoreUnchecked covers a form held with the Browser cookies row unchecked.
//
// It opens again with the row unchecked and its browser kept, and the Google account row checked.
// It also covers a hold of another kind, which changes nothing.
func TestYouTubeRestoreUnchecked(t *testing.T) {
	t.Parallel()

	held := &youTubeHeld{
		clientID: secrets.New(accounts.BoardClientID), choice: browsers.Cookies{Browser: "brave", Profile: ""},
		cookies: false, google: true,
	}

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{})

	f.Restore("not YouTube's")
	assert.Equal(t, accounts.Ways{}, checkedMode(f))

	f.Restore(held)
	assert.Equal(t, accounts.Ways{Google: true}, checkedMode(f))
	assert.Equal(t, "brave", f.browserName())
	assert.Empty(t, f.profileName())
}

// checkedMode returns the ways to sign in that the form has checked.
//
// Parameters:
//   - f: the form.
//
// Returns:
//   - accounts.Ways: the ways, or none for neither.
func checkedMode(f *Form) accounts.Ways {
	login := youtubelogin.Login{Cookies: nil, Channel: "", Google: f.google}
	if f.cookies {
		login.Cookies = &browsers.Cookies{Browser: browsers.FallbackBrowser, Profile: ""}
	}

	return accounts.WaysOf(login)
}
