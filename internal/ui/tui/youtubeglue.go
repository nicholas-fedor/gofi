// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"
)

// YouTubeTools checks yt-dlp and finds the browsers yt-dlp reads cookies from, for the YouTube
// dialogs.
type YouTubeTools = youtubedialog.Tools

// landYouTube takes in the outcome of adding a YouTube source, of signing in to its Google
// account again, or of saving its edit, as the servers' outcomes are taken in: an added source
// joins the sources, and a source signed in to or edited takes the old one's place, and either
// is tested at once. A failed add or edit is logged, unless its dialog stopped it, and the
// dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources, or nil when the add
//     failed.
func (m *Model) landYouTube(msg *youtubedialog.AddedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.Err, context.Canceled):
		return nil
	case msg.Err != nil:
		m.log.Warn().Err(msg.Err).Msg("could not save the YouTube source")

		return nil
	case msg.Relinked:
		return m.replaceSource(&msg.Source)
	default:
		return m.joinSource(&msg.Source)
	}
}

// landYouTubeSecrets hands a Google sign-in whose secrets store did not answer, or is locked, to
// the flow that opens the store, with the secrets file chosen, which opens the dialog again as
// it asks once the store opens.
//
// Parameters:
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: the command the flow starts.
func (m *Model) landYouTubeSecrets(msg *youtubedialog.SecretsMsg) tea.Cmd {
	key, held := msg.Key, msg.Form

	var flow serverFlow

	switch msg.Reopen {
	case youtubedialog.ReopenSignIn:
		flow = signInFlow(key)
	case youtubedialog.ReopenEdit:
		flow = editFlow(key)
	case youtubedialog.ReopenEditGoogle:
		flow = youTubeEditGoogleFlow(key)
	default:
		flow = youTubeAgainFlow(held)
	}

	return m.landSecretsChecked(&secretsCheckedMsg{err: msg.Err, flow: flow, choice: keyringdialog.FileControl})
}

// openYouTube opens the Add YouTube dialog with the rows mode names checked, which checks yt-dlp
// as it opens, unless the model has nothing to add YouTube sources with.
//
// Parameters:
//   - mode: the ways checked as the dialog opens.
//
// Returns:
//   - tea.Cmd: the check of yt-dlp and the search for the browsers, or nil.
func (m *Model) openYouTube(mode youtube.Mode) tea.Cmd {
	if !m.offersYouTube() {
		return nil
	}

	return m.openYouTubeDialog(youtubedialog.New(m.youtubeDeps(), mode))
}

// openYouTubeAgain opens the Add YouTube dialog with the Google account row checked once the
// secrets store opened for it, with what its form held before, when the flow carries that.
//
// Parameters:
//   - held: what the form held, or nil.
//
// Returns:
//   - tea.Cmd: the check of yt-dlp and the search for the browsers, or nil.
func (m *Model) openYouTubeAgain(held *youtubedialog.Form) tea.Cmd {
	if !m.offersYouTube() {
		return nil
	}

	again := youtubedialog.New(m.youtubeDeps(), youtube.ModeGoogle)
	if held != nil {
		again.Restore(held)
	}

	return m.openYouTubeDialog(again)
}

// openYouTubeDialog opens a YouTube dialog, which starts what it starts as it opens.
//
// Parameters:
//   - opened: the dialog.
//
// Returns:
//   - tea.Cmd: what the dialog starts, or nil when it did not open.
func (m *Model) openYouTubeDialog(opened *youtubedialog.Dialog) tea.Cmd {
	if !m.openDialog(opened) {
		return nil
	}

	return opened.Open()
}

// openYouTubeEdit opens the Edit dialog of a YouTube source, which checks yt-dlp and finds the
// browsers as it opens, unless the model has nothing to edit YouTube sources with.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the check of yt-dlp, the search for the browsers and the read of the client ID,
//     or nil.
func (m *Model) openYouTubeEdit(src *source.Connection) tea.Cmd {
	if !m.offersYouTube() {
		return nil
	}

	return m.openYouTubeDialog(m.youtubeEdit(src))
}

// openYouTubeEditGoogle opens the Edit dialog of the YouTube source with key with its Google
// account row checked and the focus in the Client ID field, as the dialog opens again once the
// secrets store a new Google account goes to is open.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: what the dialog starts as it opens, or nil.
func (m *Model) openYouTubeEditGoogle(key string) tea.Cmd {
	src, ok := m.lineup.byKey(key)
	if !ok || !m.offersYouTube() {
		return nil
	}

	edit := m.youtubeEdit(&src)
	edit.UseGoogle()

	return m.openYouTubeDialog(edit)
}

// openYouTubeSignIn opens the dialog that signs in to a YouTube source's Google account again,
// which asks Google for a code as it opens, unless the model has nothing to sign in with.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the call for the code, or nil.
func (m *Model) openYouTubeSignIn(src *source.Connection) tea.Cmd {
	if !m.offersYouTube() {
		return nil
	}

	return m.openYouTubeDialog(youtubedialog.NewSignIn(m.youtubeDeps(), &signin.Source{
		Key: src.Key, Name: src.Name, URL: "", User: "",
	}))
}

// offersYouTube reports whether the model offers YouTube: it adds sources and checks yt-dlp.
//
// Returns:
//   - bool: whether the YouTube dialogs open.
func (m *Model) offersYouTube() bool {
	return m.opts.SignIn != nil && m.opts.YouTube.Probe != nil
}

// youtubeDeps returns what the YouTube dialogs call: the model's sign-in and YouTube tools, the model's
// lifetime their waits derive from, how the model runs their calls, and the clock the countdown
// counts with.
//
// Returns:
//   - youtubedialog.Deps: the dependencies.
func (m *Model) youtubeDeps() youtubedialog.Deps {
	return youtubedialog.Deps{
		Parent: m.ctx, Accounts: m.opts.SignIn, Tools: m.opts.YouTube, Run: m.run, Now: m.view.now,
	}
}

// youtubeEdit returns the Edit dialog of a YouTube source, with how the Sources view's card says
// it reaches the account.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - *youtubedialog.Dialog: the dialog.
func (m *Model) youtubeEdit(src *source.Connection) *youtubedialog.Dialog {
	login, kept := m.view.sources.YouTubeLogin(src.Key)

	return youtubedialog.NewEdit(m.youtubeDeps(), &signin.Source{Key: src.Key, Name: src.Name, URL: "", User: ""},
		login, kept)
}

// youtubeOutcome takes in the outcomes of the YouTube flows that change the model whether their
// dialog still shows or not: a source added, signed in to or edited, and a Google sign-in that
// hands over to the secrets store.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) youtubeOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case youtubedialog.AddedMsg:
		return m.landYouTube(&msg), true
	case youtubedialog.SecretsMsg:
		return m.landYouTubeSecrets(&msg), true
	default:
		return nil, false
	}
}

// youTubeAgainFlow returns the flow that opens Add YouTube again with the Google account row
// checked and what its form held, but for the client secret, which never leaves the dialog that
// typed it.
//
// Parameters:
//   - held: what the form held, or nil to open it empty on the Google account.
//
// Returns:
//   - serverFlow: the flow.
func youTubeAgainFlow(held *youtubedialog.Form) serverFlow {
	return serverFlow{open: func(m *Model) tea.Cmd { return m.openYouTubeAgain(held) }}
}

// youTubeEditGoogleFlow returns the flow that opens the Edit dialog of the YouTube source with key,
// with its Google account row checked.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - serverFlow: the flow.
func youTubeEditGoogleFlow(key string) serverFlow {
	return serverFlow{open: func(m *Model) tea.Cmd { return m.openYouTubeEditGoogle(key) }}
}
