// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"

	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// AddPlex adds the account's only Plex server to the sandbox as a music server named name,
// through gofi source add plex. gofi signs in through the plex.tv that GOFI_E2E_PLEX_TV names in
// [harness.Options.Env], such as the fake in package plextest. The fake approves the sign-in. It keeps
// credentials in an encrypted secrets file locked with passphrase. It creates the file with gofi
// auth init when the sandbox has none. Start gofi with the same [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Den.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddPlex(ctx context.Context, sb *harness.Sandbox, name, passphrase string) error {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return err
	}

	_, err = sb.Run(ctx, passphrase+"\n", "source", "add", "plex", name)

	return err
}
