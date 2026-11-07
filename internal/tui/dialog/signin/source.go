// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

// Source is a source a dialog signs in to again or edits: its key and name, and the address, user
// and sign-in method its card knows.
type Source struct {
	// Key is the source's key, such as "subsonic:3".
	Key string
	// Name is what the sidebar calls the source, such as "Navidrome".
	Name string
	// URL is the server address, or "" for a source that has none.
	URL string
	// User is the account name on the server, or "" for an account that logs in with a key.
	User string
	// Method is the method the source signs in with, as its kind names it, or "" when the card does
	// not know it.
	Method string
}
