// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
)

// listenBrainzVariable names the ListenBrainz API root of a gofi built with the e2e tag.
const listenBrainzVariable = "GOFI_E2E_LISTENBRAINZ_URL"

// ListenBrainzEnv returns the variable that points a gofi built with the e2e tag at a fake
// ListenBrainz, for [Options.Env]. Other builds never read it.
//
// Parameters:
//   - url: the fake's API root.
//
// Returns:
//   - string: the KEY=value entry.
func ListenBrainzEnv(url string) string {
	return listenBrainzVariable + "=" + url
}

// LinkListenBrainz links ListenBrainz in the sandbox with token, through gofi scrobble
// listenbrainz login, which checks the token with the fake that [ListenBrainzEnv] names. It
// keeps the token in an encrypted secrets file locked with passphrase, which it creates with
// gofi auth init when the sandbox has none. Start gofi with the same [Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox, whose environment names the fake.
//   - token: the ListenBrainz token.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func LinkListenBrainz(ctx context.Context, sb *Sandbox, token, passphrase string) error {
	err := sb.initSecrets(ctx, passphrase)
	if err != nil {
		return err
	}

	_, err = sb.Run(ctx, passphrase+"\n"+token+"\n", "scrobble", "listenbrainz", "login")

	return err
}
