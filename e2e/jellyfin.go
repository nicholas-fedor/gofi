// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// AddJellyfin adds server to the sandbox as a music server named name. It keeps credentials in
// an encrypted secrets file locked with passphrase. It creates the file with gofi auth init when
// the sandbox has none. Then it logs in with a password through gofi source add jellyfin. Start
// gofi with the same [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Den.
//   - server: the fake server.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddJellyfin(ctx context.Context, sb *harness.Sandbox, name string, server *jellyfintest.Fake, passphrase string) error {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return err
	}

	_, err = sb.Run(ctx, passphrase+"\n"+server.Password+"\n",
		"source", "add", "jellyfin", name, server.URL(), "--user", server.User)

	return err
}
