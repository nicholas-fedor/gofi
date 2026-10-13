// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

// Origin names a list items are queued from, such as a server's playlist or one of gofi's own.
type Origin struct {
	// Source is the key of the list's source, such as navidrome:3 or gofi, or "".
	Source string
	// Ref identifies the list within its source, or "". It is opaque and never an address.
	Ref string
}
