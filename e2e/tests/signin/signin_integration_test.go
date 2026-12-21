// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package signin_test

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

// TestLinkPlex covers signing in to a Plex server again through the Link Plex dialog, once plex.tv
// has refused gofi's sign-in:
//   - a test of the card finds the server not linked.
//   - Sign in opens the dialog with the short code to enter at plex.tv/link.
//   - once the fake plex.tv approves the code, the dialog closes. The card tests the server at
//     once and shows it connected.
//   - the server lists its albums with its new token.
//
// No token of the fake's reaches the log. gofi reaches the fake plex.tv through
// GOFI_E2E_PLEX_TV.
func TestLinkPlex(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return err
			}

			err = setup.AddPlex(ctx, sb, "Den", suite.Passphrase)

			// The server refuses the stored token, and plex.tv the account token that would renew
			// it. The server then needs a new sign-in, which waits for the test to approve.
			fake.Expire()
			fake.Revoke()
			fake.Hold(math.MaxInt)

			return err
		},
		Binary: suite.Binary, Passphrase: suite.Passphrase, Args: nil, Env: []string{e2eenv.PlexTVEnv + "=" + fake.URL()},
		Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the card", suite.ContainsAll("Sources 2 configured", "╭─ Den ─ Plex", "Test"), suite.ScreenTimeout)

	tui.Press("down", "enter")
	tui.WaitForFunc(t, "the card to sign in to", suite.ContainsAll("▲ not linked", "Not linked", "Sign in"),
		suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the Link Plex dialog", suite.ContainsAll("╭─ Link Plex ─", "plex.tv/link", "K 7 Q 4",
		"Waiting for approval"), suite.ScreenTimeout)
	tui.Snapshot("link-plex")

	fake.Hold(0)
	tui.WaitForFunc(t, "the linked server", func(screen []string) bool {
		return !terminal.Contains(screen, "Link Plex") && !terminal.Contains(screen, "not linked") &&
			terminal.Contains(screen, "╭─ Den ─ Plex") && terminal.Contains(screen, "● connected")
	}, suite.ScreenTimeout)
	tui.Snapshot("link-plex-linked")

	tui.Press(terminal.ViewAlbums, "]")
	tui.WaitForFunc(t, "the server's albums", suite.ContainsAll("Den ▾", "Album 3-0", "Album 3-1"), suite.ScreenTimeout)
	tui.Snapshot("link-plex-albums")

	// The fake's account, server, and transient tokens each start the same way.
	log := tui.Term().Sandbox().Log()
	for _, token := range []string{fake.ServerToken(), "account-token-", "server-token-", "transient-"} {
		assert.NotContains(t, log, token, "no token reaches the log")
	}
}

// TestJellyfinQuickConnect covers signing in to a Jellyfin server again through Quick Connect, once
// the server has refused gofi's token:
//   - a test of the card finds it needs a sign-in.
//   - Sign in opens the dialog with the address filled in.
//   - enter asks the server for a code.
//   - once the fake approves the code in Jellyfin, the dialog closes. The card tests the server
//     at once and shows it connected.
//   - the server lists its albums with the new token.
//
// No token, Quick Connect secret, or password reaches the log.
func TestJellyfinQuickConnect(t *testing.T) {
	t.Parallel()

	server := jellyfintest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	var revoked string

	tui := suite.StartFull(t, suite.Passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		err := setup.AddJellyfin(ctx, sb, "Den", server, suite.Passphrase)

		revoked = server.Token()
		server.Revoke()

		return err
	})

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the card", suite.ContainsAll("Sources 2 configured", "╭─ Den ─ Jellyfin", "Test"),
		suite.ScreenTimeout)

	tui.Press("down", "enter")
	tui.WaitForFunc(t, "the card to sign in to", suite.ContainsAll("▲ sign in", "Sign in"), suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the sign-in dialog", suite.ContainsAll("╭─ Sign in to Den ─", server.URL(), "Use password"),
		suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the Quick Connect code", suite.ContainsAll("Quick Connect code", "3 1 4 1 5 9",
		"Waiting for approval in Jellyfin"), suite.ScreenTimeout)
	tui.Snapshot("jellyfin-quick-connect")

	server.Approve()
	tui.WaitForFunc(t, "the signed-in server", func(screen []string) bool {
		return !terminal.Contains(screen, "Sign in to Den") && !terminal.Contains(screen, "▲ sign in") &&
			terminal.Contains(screen, "╭─ Den ─ Jellyfin") && terminal.Contains(screen, "● connected")
	}, suite.ScreenTimeout)
	tui.Snapshot("jellyfin-signed-in")

	tui.Press(terminal.ViewAlbums, "]")
	tui.WaitForFunc(t, "the server's albums", suite.ContainsAll("Den ▾", "Geogaddi", "Heligoland"), suite.ScreenTimeout)
	tui.Snapshot("jellyfin-quick-connect-albums")

	log := tui.Term().Sandbox().Log()
	for _, secret := range []string{revoked, server.Token(), "e2e-jellyfin-token-", server.Secret, server.Password} {
		assert.NotContains(t, log, secret, "no credential reaches the log")
	}
}

// TestAddSubsonicAPIKey covers gofi source add subsonic --api-key, which signs in with an
// OpenSubsonic API key rather than a password. The server's albums then list through the key.
func TestAddSubsonicAPIKey(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := suite.StartFull(t, suite.Passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonicKey(ctx, sb, "Navidrome", server, suite.Passphrase)
	})

	tui.Press("]")
	tui.WaitForFunc(t, "the server's albums", suite.ContainsAll("source Navidrome ▾", "Geogaddi", "Heligoland"),
		suite.ScreenTimeout)
}
