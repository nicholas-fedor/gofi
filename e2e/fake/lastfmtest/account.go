// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfmtest

// The API account and the user a fake Last.fm knows, distinctive so the leak checks can look
// for them.
const (
	// Key is the API key, which the authorization page carries.
	Key = "e2e-lastfm-api-key-5c1d"
	// Secret is the shared secret that signs every call.
	Secret = "e2e-lastfm-shared-secret-9e2b"
	// Session is the session key a sign-in hands out.
	Session = "e2e-lastfm-session-key-07aa"
	// User is the user's name.
	User = "nick"
)

// E2EAccount returns what a fake Last.fm for the end-to-end tests knows, for [New].
//
// Returns:
//   - Account: the API account, the user and the session key.
func E2EAccount() Account {
	return Account{Key: Key, Secret: Secret, User: User, Session: Session}
}
