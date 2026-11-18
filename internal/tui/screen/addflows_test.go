// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/tui"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// gateKeeper is a secrets store that answers checks with err.
type gateKeeper struct {
	// err is what every check returns.
	err error
}

// CheckSecrets returns the fake's error.
//
// Returns:
//   - error: the fake's error.
func (f *gateKeeper) CheckSecrets(context.Context) error {
	return f.err
}

// KeepSecretsFile keeps nothing, since the tests never hand the terminal over.
//
// Returns:
//   - error: nil.
func (*gateKeeper) KeepSecretsFile(context.Context, secrets.Asker) error {
	return nil
}

// fullAccounts returns the sign-ins of every kind of source the add source menu lists, with a
// YouTube fake that finds the boards' yt-dlp with Deno and a SoundCloud fake that adds the boards'
// SoundCloud source.
//
// The fakes of SoundCloud and YouTube serve over the network, so a test builds them outside its
// synctest bubble.
//
// Parameters:
//   - t: the test, outside any bubble.
//
// Returns:
//   - *accountstest.Accounts: the sign-ins.
func fullAccounts(t *testing.T) *accountstest.Accounts {
	t.Helper()

	tested := &accountstest.TestedServer{Err: nil, Tests: 0}
	accts := accountstest.NewAccounts(t)
	accts.SoundCloud = accountstest.NewSoundCloud(t, &source.Connection{
		Searcher: tested, Test: tested.Test, Key: accountstest.SoundCloudKey, Name: "SoundCloud",
		Kind: accounts.KindSoundCloud, Label: "SoundCloud", Host: "soundcloud.com", Status: source.StatusConnected,
		InSearch: true, PlaylistsOnly: true,
	})
	accts.YouTube = accountstest.NewYouTube(t, &source.Connection{
		Key: accountstest.YouTubeKey, Name: "YouTube", Kind: "youtube", Label: "YouTube", Host: "youtube.com",
		InSearch: true, Status: source.StatusUnchecked,
	})

	return accts
}

// signingIn returns the options and settings of a mouse rig that signs in through accts, checks
// yt-dlp and finds the browsers through its YouTube fake, and opens the secrets store through
// keeper when one is given.
//
// Parameters:
//   - accts: the sign-ins.
//   - keeper: the secrets store, or nil for none.
//
// Returns:
//   - *rig.Config: the settings and the change to the options.
func signingIn(accts *accountstest.Accounts, keeper *gateKeeper) *rig.Config {
	return &rig.Config{
		Settings: nil,
		Options: func(opts *tui.Options) {
			opts.SignIn = accts
			opts.YouTube = tui.YouTubeTools{Probe: accts.YouTube.Probe, Browsers: accts.YouTube.Browsers}

			if keeper != nil {
				opts.Secrets = keeper
			}
		},
		Sources: nil,
	}
}

// TestAddMenuSecretsGate covers an entry of the add source menu opening its flow through the
// secrets store's check, which opens the No keyring available dialog for the flow while no
// keyring answers.
//
// Once a keyring answers, the dialog's retry opens the flow it holds, which is Jellyfin's.
func TestAddMenuSecretsGate(t *testing.T) {
	t.Parallel()

	accts := fullAccounts(t)

	synctest.Test(t, func(t *testing.T) {
		keeper := &gateKeeper{err: fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)}
		files := designAlbums()
		r := rigOver(t, 120, 36, files, files, signingIn(accts, keeper))

		r.Press(panelview.TabSources.Key(), "n", "enter")
		require.Contains(t, r.Frame(), "No keyring available", "the check opens the keyring dialog in the flow's place")
		require.NotContains(t, r.Frame(), accountdialog.Jellyfin().Title)

		keeper.err = nil
		r.Press("down", "enter")
		assert.Contains(t, r.Frame(), accountdialog.Jellyfin().Title)
	})
}

// TestAddMenuYouTubeSkipsGate covers YouTube in the add source menu while no keyring answers.
//
// Its dialog opens at once, without the secrets store's check, since no account and the browser
// cookies keep no credentials. It checks yt-dlp as it opens.
func TestAddMenuYouTubeSkipsGate(t *testing.T) {
	t.Parallel()

	accts := fullAccounts(t)

	synctest.Test(t, func(t *testing.T) {
		keeper := &gateKeeper{err: fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)}
		files := designAlbums()
		r := rigOver(t, 120, 36, files, files, signingIn(accts, keeper))

		r.Press(panelview.TabSources.Key(), "n", "j", "j", "j", "j", "enter")

		require.NotContains(t, r.Frame(), "No keyring available", "the dialog opens in place of the keyring dialog")
		require.Contains(t, r.Frame(), accountdialog.YouTube().Title)
		assert.Equal(t, youtubelogin.ModeNone, youTubeMode(r.Rig))
		assert.Equal(t, "probe", accts.YouTube.Called())
		assert.Contains(t, r.Frame(), "yt-dlp 2026.08.19 · deno 2.9.7", "the check of yt-dlp landed")
	})
}

// youTubeMode returns the ways to YouTube the open YouTube dialog has checked, read from its Google
// account and Browser cookies rows on the frame.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - youtubelogin.Mode: the ways, [youtubelogin.ModeNone] for neither.
func youTubeMode(r *rig.Rig) youtubelogin.Mode {
	var login youtubelogin.Login

	for _, line := range r.Lines() {
		checked := strings.Contains(line, style.GlyphChecked)

		switch {
		case strings.Contains(line, "Browser cookies") && checked:
			login.Cookies = &browsers.Cookies{Browser: "firefox", Profile: ""}
		case strings.Contains(line, "Google account") && checked:
			login.Google = true
		default:
			// Another line of the frame.
		}
	}

	return login.Mode()
}

// TestAddYouTubeFlow covers adding YouTube from the Sources view.
//
// The add source menu's YouTube entry opens the dialog, which checks yt-dlp. Add source adds the
// source with no account, and the dialog closes. The source joins the sources and is tested at
// once.
//
// The Sources view lists the source's card, which tells the test answered.
func TestAddYouTubeFlow(t *testing.T) {
	t.Parallel()

	accts := fullAccounts(t)
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}
	accts.YouTube.Source.Searcher, accts.YouTube.Source.Test = tested, tested.Test

	synctest.Test(t, func(t *testing.T) {
		files := designAlbums()
		r := rigOver(t, 120, 36, files, files, signingIn(accts, nil))

		r.Press(panelview.TabSources.Key(), "n", "j", "j", "j", "j", "enter")
		require.Contains(t, r.Frame(), accountdialog.YouTube().Title)
		assert.Contains(t, r.Frame(), "✓ yt-dlp", "the check landed")

		r.Press("shift+tab", "enter")
		assert.NotContains(t, r.Frame(), accountdialog.YouTube().Title, "the add closed the dialog")

		_, card := r.cellOf(t, "╭─ YouTube", fullTop)
		assert.Contains(t, r.Lines()[card], "● connected", "the source joined the sources, and the test answered")
		assert.Equal(t, 1, tested.Tests)
		assert.Equal(t, "probe\nanonymous", accts.YouTube.Called())
	})
}
