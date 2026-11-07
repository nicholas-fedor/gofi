// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// LinkLastfm links Last.fm in the sandbox through gofi scrobble lastfm login, with the API
// account of [lastfmtest.E2EAccount]. It runs against the fake that GOFI_E2E_LASTFM_URL names, which must allow
// every token at once with [lastfmtest.Fake.AllowAll]. It keeps the credentials in an encrypted
// secrets file locked with passphrase. It creates the file with gofi auth init when the sandbox
// has none. Start gofi with the same [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox, whose environment names the fake.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - string: what the command printed, the authorization page among it.
//   - error: the command failure.
func LinkLastfm(ctx context.Context, sb *harness.Sandbox, passphrase string) (string, error) {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return "", err
	}

	return sb.Run(ctx, passphrase+"\n"+lastfmtest.Key+"\n"+lastfmtest.Secret+"\n", "scrobble", "lastfm", "login")
}
