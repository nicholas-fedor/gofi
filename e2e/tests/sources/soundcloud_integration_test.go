// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package sources_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

// redirectURI is the redirect address gofi asks the user to register with their SoundCloud app.
const redirectURI = "http://127.0.0.1:8765/callback"

// TestSoundCloud covers SoundCloud added headless with "gofi source add soundcloud" against a fake
// SoundCloud that GOFI_E2E_SOUNDCLOUD names.
//
// It signs in by pasting the address the browser ended on. The command prints the redirect URI and
// the link and adds the account.
//
// In the TUI, the search finds a track in the SoundCloud group. The command's output and the log
// contain no secret. With ffmpeg installed, enter plays it through AAC over HLS from the fake's
// CDN, without ever giving it the token.
func TestSoundCloud(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, &soundcloudtest.Options{Direct: true})
	env := []string{e2eenv.SoundCloudEnv + "=" + fake.URL()}

	var added string

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			seedErr := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if seedErr != nil {
				return seedErr
			}

			var addErr error

			added, addErr = setup.AddSoundCloud(ctx, sb, env, suite.Passphrase, soundcloudtest.ClientID,
				soundcloudtest.ClientSecret)

			return addErr
		},
		Binary: suite.Binary, Passphrase: suite.Passphrase, Args: nil, Env: env, Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	assert.Contains(t, added, "Register this redirect URI in your SoundCloud app:\n\n  "+redirectURI)
	assert.Contains(t, added, "Added SoundCloud (SoundCloud · nick)")

	tui.Press("/")
	tui.Type("night drive")
	tui.WaitForFunc(t, "the SoundCloud group", suite.ContainsAll("SoundCloud", "Night Drive"), suite.ScreenTimeout)
	require.NotEmpty(t, fake.Calls())

	t.Cleanup(func() {
		for _, text := range []string{added, tui.Term().Sandbox().Log()} {
			for _, secret := range []string{
				soundcloudtest.ClientSecret, soundcloudtest.AccessPrefix, soundcloudtest.RefreshPrefix,
				soundcloudtest.CodePrefix, soundcloudtest.Signature,
			} {
				assert.NotContains(t, text, secret, "a secret, %q, reached the output or the log", secret)
			}
		}
	})

	if errors.Is(fixture.NeedFFmpeg(), fixture.ErrNoFFmpeg) {
		t.Skip("ffmpeg is not installed, so the track does not play")
	}

	tui.Press("enter", "enter")
	tui.WaitForFunc(t, "the track playing", suite.ElapsedAtLeast(time.Second, 5*time.Second), suite.ScreenTimeout)

	assert.Contains(t, fake.CDNCalls(), "GET /media/aac160/aac-0.m4s")
	assert.Zero(t, fake.Leaks(), "the CDN never sees the token")
}

// TestSoundCloudAddInTUI covers adding SoundCloud through the TUI against a fake SoundCloud that
// GOFI_E2E_SOUNDCLOUD names. It signs in by pasting the address the browser ended on:
//   - the add source menu's SoundCloud entry asks for the secrets file's passphrase. Then it
//     opens Add SoundCloud with the redirect URI to register.
//   - Add source shows the wait.
//   - Copy link copies the sign-in link.
//   - pasting in the address its redirect names adds the source, whose card counts its playlists.
//   - the Playlists view lists Likes, Reposts, and the account's playlists. Likes dims its preview
//     and its blocked track.
//   - with ffmpeg installed, enter plays its first track from the fake's CDN, which never sees the
//     token.
//
// The screen, the log, and the files of the sandbox contain no secret. The pasted address shows
// masked because it has the one-time code.
func TestSoundCloudAddInTUI(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, &soundcloudtest.Options{Direct: true})
	tui := suite.StartSecrets(t, e2eenv.SoundCloudEnv+"="+fake.URL())

	tui.Press(terminal.ViewSources, "n")
	tui.WaitFor(t, "│ SoundCloud ", suite.ScreenTimeout)
	tui.Press("j", "j", "j", "enter")
	tui.Answer(t, suite.SecretsPrompt, suite.Passphrase)
	tui.WaitForFunc(t, "the Add SoundCloud dialog", suite.ContainsAll(
		"╭─ Add SoundCloud ─", "Your own app from soundcloud.com/you/apps.", "Redirect URI "+redirectURI,
		"Client ID", "Client secret",
	), suite.ScreenTimeout)

	tui.Type(soundcloudtest.ClientID)
	tui.Press("tab")
	tui.Type(soundcloudtest.ClientSecret)
	tui.Press("enter")
	tui.WaitForFunc(t, "the wait for approval", func(screen []string) bool {
		// The CLI test may hold the redirect address, which leaves the sign-in to the paste.
		return terminal.Contains(screen, "Open secure.soundcloud.com/authorize and allow gofi.") &&
			(terminal.Contains(screen, "◐ Waiting for approval") || terminal.Contains(screen, "▲ Cannot listen on"))
	}, suite.ScreenTimeout)
	tui.Snapshot("soundcloud-authorize")

	tui.Press("tab", "enter")

	back, err := setup.Browse(t.Context(), tui.Clipboard(t, suite.ScreenTimeout))
	require.NoError(t, err)

	tui.Press("shift+tab")
	tui.Type(back)
	tui.Press("enter")
	tui.WaitForFunc(t, "the source added and tested", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Add SoundCloud ─") && terminal.Contains(screen, "SoundCloud ─ SoundCloud") &&
			terminal.Contains(screen, "soundcloud.com · nick · 5 playlists · in search")
	}, suite.ScreenTimeout)

	tui.Press(terminal.ViewPlaylists)
	tui.WaitFor(t, "source gofi ▾", suite.ScreenTimeout)
	tui.Press("]")
	tui.WaitForFunc(t, "the account's playlists", suite.ContainsAll(
		"source SoundCloud ▾", "Playlists 5", "Likes", "Reposts", "Road Trip", "Late Night",
	), suite.ScreenTimeout)
	assert.Regexp(t, `Reposts\s+nick\s+│`, tui.Term().Text(),
		"Reposts shows no count or length, which SoundCloud does not give")

	tui.Press("enter")
	tui.WaitForFunc(t, "Likes with its held-back tracks dimmed", suite.ContainsAll(
		"Night Drive", "Morning Light", "preview only", "unavailable",
	), suite.ScreenTimeout)
	tui.Snapshot("soundcloud-likes")

	t.Cleanup(func() {
		suite.NoLeaks(t, tui, soundcloudtest.ClientSecret, soundcloudtest.AccessPrefix, soundcloudtest.RefreshPrefix,
			soundcloudtest.Signature, suite.Passphrase)

		// The one-time code is too short for the scan of the sandbox's files, so the screen and the
		// log are checked for it alone.
		for _, text := range []string{tui.Term().Output(), tui.Term().Sandbox().Log()} {
			assert.NotContains(t, text, soundcloudtest.CodePrefix, "the pasted code never shows")
		}
	})

	if errors.Is(fixture.NeedFFmpeg(), fixture.ErrNoFFmpeg) {
		t.Skip("ffmpeg is not installed, so the track does not play")
	}

	tui.Press("enter")
	tui.WaitForFunc(t, "the track playing", suite.ElapsedAtLeast(time.Second, 5*time.Second), suite.ScreenTimeout)
	tui.WaitFor(t, "● SoundCloud", suite.ScreenTimeout)

	assert.Contains(t, fake.CDNCalls(), "GET /media/aac160/aac-0.m4s")
	assert.Zero(t, fake.Leaks(), "the CDN never sees the token")
}
