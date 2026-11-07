// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// AddYouTubeGoogle turns YouTube on in the sandbox with gofi source add youtube --google. The
// command runs the fake yt-dlp for its version. It signs in to the Google that GOFI_E2E_GOOGLE
// names in [harness.Options.Env], such as the fake in package googletest. That fake approves the sign-in.
// The passphrase of the secrets file, then the OAuth client's ID and secret, go on standard input
// as the command asks for them. It keeps the client and the refresh token in an encrypted secrets
// file locked with passphrase. It creates the file with gofi auth init when the sandbox has none.
// Start gofi with the same [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox, whose PATH holds the fake yt-dlp.
//   - passphrase: the secrets file's passphrase.
//   - id: the OAuth client ID.
//   - secret: the OAuth client secret.
//   - flags: more of the command's flags, such as --cookies-from-browser firefox.
//
// Returns:
//   - error: the command failure.
func AddYouTubeGoogle(ctx context.Context, sb *harness.Sandbox, passphrase, id, secret string, flags ...string) error {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return err
	}

	answers := strings.Join([]string{passphrase, id, secret, ""}, "\n")

	_, err = sb.Run(ctx, answers, append([]string{"source", "add", "youtube", "--google"}, flags...)...)

	return err
}
