// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

// The sign-in methods of a Jellyfin server, and the name of one.
const (
	// MethodPassword signs in with the address, the user and the password.
	MethodPassword = "password"
	// MethodQuickConnect signs in with the address and a code the user approves in Jellyfin.
	MethodQuickConnect = "quick-connect"
	// Name names Jellyfin servers: on the first run's button and in the add source menu, and as
	// the name of a server added.
	Name = "Jellyfin"
)
