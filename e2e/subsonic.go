// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// AddSubsonic adds server to the sandbox as a music server named name. It keeps credentials in
// an encrypted secrets file locked with passphrase. It creates the file with gofi auth init when
// the sandbox has none. Then it logs in with gofi source add subsonic. Start gofi with the same
// [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Navidrome.
//   - server: the fake server.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddSubsonic(ctx context.Context, sb *harness.Sandbox, name string, server *subsonictest.Fake, passphrase string) error {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return err
	}

	_, err = sb.Run(ctx, passphrase+"\n"+server.Password+"\n",
		"source", "add", "subsonic", name, server.URL(), "--user", server.User)

	return err
}

// AddSubsonicKey adds server to the sandbox as a music server named name, as [AddSubsonic] does,
// but signs in with the server's API key rather than a password.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Navidrome.
//   - server: the fake server.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddSubsonicKey(ctx context.Context, sb *harness.Sandbox, name string, server *subsonictest.Fake, passphrase string) error {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return err
	}

	_, err = sb.Run(ctx, passphrase+"\n"+server.APIKey+"\n",
		"source", "add", "subsonic", name, server.URL(), "--api-key")

	return err
}
