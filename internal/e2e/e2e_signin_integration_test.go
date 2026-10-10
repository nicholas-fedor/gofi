// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/e2e"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// TestLinkPlex covers signing in to a Plex server again through the Link Plex dialog, once
// plex.tv has refused gofi's sign-in: a test of the card finds the server not linked, Sign in
// opens the dialog with the short code to enter at plex.tv/link, and once the fake plex.tv approves it the
// dialog closes, the card leaves sign-in and the server lists its albums with its new token. No
// token of the fake's reaches the log. gofi reaches the fake plex.tv through GOFI_E2E_PLEX_TV.
func TestLinkPlex(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})

	tui := e2e.Start(t, e2e.Options{
		Setup: func(ctx context.Context, sb *e2e.Sandbox) error {
			err := e2e.SeedLibrary(ctx, sb, e2e.DefaultLibrary())
			if err != nil {
				return err
			}

			err = e2e.AddPlex(ctx, sb, "Den", passphrase)

			// The server refuses the stored token, and plex.tv the account token that would
			// renew it, so the server needs a new sign-in, which waits for the test to approve.
			fake.Expire()
			fake.Revoke()
			fake.Hold(math.MaxInt)

			return err
		},
		Binary: binary, Passphrase: passphrase, Args: nil, Env: []string{plex.TVEnv + "=" + fake.URL()},
		Width: fullWidth, Height: fullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	tui.Press("6")
	tui.WaitForFunc(t, "the card", containsAll("Sources 2 configured", "╭─ Den ─ Plex", "Test"), screenTimeout)

	tui.Press("down", "enter")
	tui.WaitForFunc(t, "the card to sign in to", containsAll("▲ not linked", "Not linked", "Sign in"),
		screenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the Link Plex dialog", containsAll("╭─ Link Plex ─", "plex.tv/link", "K 7 Q 4",
		"Waiting for approval"), screenTimeout)
	tui.Snapshot("link-plex")

	fake.Hold(0)
	tui.WaitForFunc(t, "the linked server", func(screen []string) bool {
		return !e2e.Contains(screen, "Link Plex") && !e2e.Contains(screen, "not linked") &&
			e2e.Contains(screen, "╭─ Den ─ Plex")
	}, screenTimeout)
	tui.Snapshot("link-plex-linked")

	tui.Press("2", "]")
	tui.WaitForFunc(t, "the server's albums", containsAll("Den ▾", "Album 3-0", "Album 3-1"), screenTimeout)
	tui.Snapshot("link-plex-albums")

	// The fake's account, server and transient tokens each start the same way.
	log := tui.Sandbox().Log()
	for _, token := range []string{fake.ServerToken(), "account-token-", "server-token-", "transient-"} {
		assert.NotContains(t, log, token, "no token reaches the log")
	}
}

// TestFirstRunSignInsFailClosed covers the first run's Plex and Jellyfin buttons with no secrets
// store to keep a token in, as in the sandbox, which has no keyring: Link Plex refuses to ask
// plex.tv for a code, and Add Jellyfin refuses to start Quick Connect, each saying why, so the
// user approves nothing that cannot be kept. The fake Jellyfin hands out no token, and plex.tv
// points at an address that answers nothing.
func TestFirstRunSignInsFailClosed(t *testing.T) {
	t.Parallel()

	server := e2e.NewJellyfin(e2e.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := e2e.Start(t, e2e.Options{
		Setup: func(_ context.Context, sb *e2e.Sandbox) error {
			return e2e.WriteLibrary(sb.Music, e2e.DefaultLibrary())
		},
		Binary: binary, Passphrase: "", Args: nil, Env: []string{plex.TVEnv + "=http://127.0.0.1:1"},
		Width: fullWidth, Height: fullHeight, Keep: false,
	})
	tui.WaitFor(t, "╭─ Welcome to gofi ─", startTimeout)

	tui.ClickText("+ Plex")
	tui.WaitForFunc(t, "Link Plex refusing", containsAll("╭─ Link Plex ─",
		"× No secrets store to keep the credentials in"), screenTimeout)
	assert.NotContains(t, tui.Text(), "K 7 Q 4")
	tui.Snapshot("first-run-plex-no-secrets")

	tui.Press("esc")
	tui.WaitForFunc(t, "the Welcome dialog again", func(screen []string) bool {
		return e2e.Contains(screen, "Welcome to gofi") && !e2e.Contains(screen, "Link Plex")
	}, screenTimeout)

	tui.ClickText("+ Jellyfin")
	tui.WaitFor(t, "╭─ Add Jellyfin ─", screenTimeout)
	tui.Type(server.URL())
	tui.Press("enter")
	tui.WaitFor(t, "× No secrets store to keep the credentials in", screenTimeout)
	assert.NotContains(t, tui.Text(), "Quick Connect code")
	assert.Empty(t, server.Token(), "no sign-in reached the server")
}

// TestJellyfinQuickConnect covers signing in to a Jellyfin server again through Quick Connect,
// once the server has refused gofi's token: a test of the card finds it needs a sign-in, Sign
// in opens the dialog with the address filled in, enter asks the server for a code, and once the fake
// approves it in Jellyfin the dialog closes, the card leaves sign-in and the server lists its
// albums with the new token. Neither token, the Quick Connect secret nor the password reach the
// log.
func TestJellyfinQuickConnect(t *testing.T) {
	t.Parallel()

	server := e2e.NewJellyfin(e2e.RemoteLibrary())
	t.Cleanup(server.Close)

	var revoked string

	tui := startFull(t, passphrase, func(ctx context.Context, sb *e2e.Sandbox) error {
		err := e2e.AddJellyfin(ctx, sb, "Den", server, passphrase)

		revoked = server.Token()
		server.Revoke()

		return err
	})

	tui.Press("6")
	tui.WaitForFunc(t, "the card", containsAll("Sources 2 configured", "╭─ Den ─ Jellyfin", "Test"),
		screenTimeout)

	tui.Press("down", "enter")
	tui.WaitForFunc(t, "the card to sign in to", containsAll("▲ sign in", "Sign in"), screenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the sign-in dialog", containsAll("╭─ Sign in to Den ─", server.URL(), "Use password"),
		screenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the Quick Connect code", containsAll("Quick Connect code", "3 1 4 1 5 9",
		"Waiting for approval in Jellyfin"), screenTimeout)
	tui.Snapshot("jellyfin-quick-connect")

	server.Approve()
	tui.WaitForFunc(t, "the signed-in server", func(screen []string) bool {
		return !e2e.Contains(screen, "Sign in to Den") && !e2e.Contains(screen, "▲ sign in") &&
			e2e.Contains(screen, "╭─ Den ─ Jellyfin")
	}, screenTimeout)
	tui.Snapshot("jellyfin-signed-in")

	tui.Press("2", "]")
	tui.WaitForFunc(t, "the server's albums", containsAll("Den ▾", "Geogaddi", "Heligoland"), screenTimeout)
	tui.Snapshot("jellyfin-quick-connect-albums")

	log := tui.Sandbox().Log()
	for _, secret := range []string{revoked, server.Token(), "e2e-jellyfin-token-", server.Secret, server.Password} {
		assert.NotContains(t, log, secret, "no credential reaches the log")
	}
}
