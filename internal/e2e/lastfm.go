// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
)

// lastfmVariable names the Last.fm API root of a gofi built with the e2e tag.
const lastfmVariable = "GOFI_E2E_LASTFM_URL"

// The API account and the user a fake Last.fm knows, distinctive so the leak checks can look
// for them.
const (
	// LastfmKey is the API key, which the authorization page carries.
	LastfmKey = "e2e-lastfm-api-key-5c1d"
	// LastfmSecret is the shared secret that signs every call.
	LastfmSecret = "e2e-lastfm-shared-secret-9e2b"
	// LastfmSession is the session key a sign-in hands out.
	LastfmSession = "e2e-lastfm-session-key-07aa"
	// LastfmUser is the user's name.
	LastfmUser = "nick"
)

// LastfmAccount returns what a fake Last.fm for the end-to-end tests knows, for
// [lastfmtest.New].
//
// Returns:
//   - lastfmtest.Account: the API account, the user and the session key.
func LastfmAccount() lastfmtest.Account {
	return lastfmtest.Account{Key: LastfmKey, Secret: LastfmSecret, User: LastfmUser, Session: LastfmSession}
}

// LastfmEnv returns the variable that points a gofi built with the e2e tag at a fake Last.fm,
// for [Options.Env]. Other builds never read it.
//
// Parameters:
//   - url: the fake's API root.
//
// Returns:
//   - string: the KEY=value entry.
func LastfmEnv(url string) string {
	return lastfmVariable + "=" + url
}

// LinkLastfm links Last.fm in the sandbox through gofi scrobble lastfm login, with the API
// account of [LastfmAccount], against the fake that [LastfmEnv] names, which must allow every
// token at once with [lastfmtest.Fake.AllowAll]. It keeps the credentials in an encrypted
// secrets file locked with passphrase, which it creates with gofi auth init when the sandbox
// has none. Start gofi with the same [Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox, whose environment names the fake.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - string: what the command printed, the authorization page among it.
//   - error: the command failure.
func LinkLastfm(ctx context.Context, sb *Sandbox, passphrase string) (string, error) {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return "", err
	}

	return sb.Run(ctx, passphrase+"\n"+LastfmKey+"\n"+LastfmSecret+"\n\n", "scrobble", "lastfm", "login")
}
