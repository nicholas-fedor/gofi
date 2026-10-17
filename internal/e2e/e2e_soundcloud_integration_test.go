// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/e2e"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// TestSoundCloud covers SoundCloud added headless with gofi source add soundcloud against a fake
// SoundCloud that GOFI_E2E_SOUNDCLOUD names, signed in by pasting the address the browser ended
// on: the command prints the redirect URI and the link, and adds the account. In the TUI, the
// search finds a track in the SoundCloud group, enter plays it through MP3 over HLS from the
// fake's CDN, which never sees the token, and no secret reaches the command's output or the log.
func TestSoundCloud(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, &soundcloudtest.Options{Direct: true})
	env := []string{soundcloud.BaseEnv + "=" + fake.URL()}

	var added string

	tui := e2e.Start(t, e2e.Options{
		Setup: func(ctx context.Context, sb *e2e.Sandbox) error {
			seedErr := e2e.SeedLibrary(ctx, sb, e2e.DefaultLibrary())
			if seedErr != nil {
				return seedErr
			}

			var addErr error

			added, addErr = e2e.AddSoundCloud(ctx, sb, env, passphrase, soundcloudtest.ClientID,
				soundcloudtest.ClientSecret)

			return addErr
		},
		Binary: binary, Passphrase: passphrase, Args: nil, Env: env, Width: fullWidth, Height: fullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	assert.Contains(t, added, "Register this redirect URI in your SoundCloud app:\n\n  "+soundcloud.RedirectURI)
	assert.Contains(t, added, "Added SoundCloud (SoundCloud · nick)")

	tui.Press("/")
	tui.Type("night drive")
	tui.WaitForFunc(t, "the SoundCloud group", containsAll("SoundCloud", "Night Drive"), screenTimeout)

	tui.Press("enter", "enter")
	tui.WaitForFunc(t, "the track playing", elapsedAtLeast(time.Second, 5*time.Second), screenTimeout)

	assert.Contains(t, fake.CDNCalls(), "GET /media/mp3/mp3-0.mp3")
	assert.Zero(t, fake.Leaks(), "the CDN never sees the token")

	for _, text := range []string{added, tui.Sandbox().Log()} {
		for _, secret := range []string{
			soundcloudtest.ClientSecret, soundcloudtest.AccessPrefix, soundcloudtest.RefreshPrefix,
			soundcloudtest.CodePrefix, soundcloudtest.Signature,
		} {
			assert.NotContains(t, text, secret, "a secret, %q, reached the output or the log", secret)
		}
	}

	require.NotEmpty(t, fake.Calls())
}
