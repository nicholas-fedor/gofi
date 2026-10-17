// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

// Source is a source a dialog signs in to again or edits: its key and name, and the address and
// user its card shows.
type Source struct {
	// Key is the source's key, such as "navidrome:3".
	Key string
	// Name is what the sidebar calls the source, such as "Navidrome".
	Name string
	// URL is the server address, or "" for a source that has none.
	URL string
	// User is the account name on the server, or "" for an account that logs in with a key.
	User string
}
